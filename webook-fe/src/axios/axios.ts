import axios from "axios";

// 本地默认 localhost:8080。云上构建设 NEXT_PUBLIC_API_BASE；与页面同主机时须带端口
//（如 http://公网IP:8080），否则打到 80 上 Nginx/Next 会得到 API 404。参见 .env.production.example。
const apiBase =
    (typeof process !== "undefined" && process.env.NEXT_PUBLIC_API_BASE
        ? process.env.NEXT_PUBLIC_API_BASE.replace(/\/+$/, "")
        : "") || "http://localhost:8080";

const instance = axios.create({
    baseURL: apiBase,
    withCredentials: true,
});

let isRefreshing = false
let pendingRequests: Array<(token: string) => void> = []

const subscribeTokenRefresh = (cb: (token: string) => void) => {
    pendingRequests.push(cb)
}

const onRefreshed = (token: string) => {
    pendingRequests.forEach((cb) => cb(token))
    pendingRequests = []
}


instance.interceptors.response.use(function (resp) {
    const newToken = resp.headers["x-jwt-token"]
    const newRefreshToken = resp.headers["x-refresh-token"]
    if (newToken) {
        localStorage.setItem("token", newToken)
    }
    if (newRefreshToken) {
        localStorage.setItem("refresh_token", newRefreshToken)
    }
    return resp
}, (err) => {
    const originalRequest = err.config
    if (err.response?.status === 401 && !originalRequest?._retry) {
        if (originalRequest?.url?.includes("/users/refresh_token")) {
            localStorage.removeItem("token")
            localStorage.removeItem("refresh_token")
            window.location.href = "/users/login"
            return Promise.reject(err)
        }
        if (isRefreshing) {
            return new Promise((resolve) => {
                subscribeTokenRefresh((token: string) => {
                    originalRequest._retry = true
                    originalRequest.headers.Authorization = "Bearer " + token
                    resolve(instance(originalRequest))
                })
            })
        }
        originalRequest._retry = true
        isRefreshing = true
        return instance.post("/users/refresh_token")
            .then((resp) => {
                const token = resp.headers["x-jwt-token"] || localStorage.getItem("token") || ""
                if (!token) {
                    throw new Error("refresh token failed")
                }
                onRefreshed(token)
                originalRequest.headers.Authorization = "Bearer " + token
                return instance(originalRequest)
            })
            .catch((refreshErr) => {
                localStorage.removeItem("token")
                localStorage.removeItem("refresh_token")
                window.location.href = "/users/login"
                return Promise.reject(refreshErr)
            })
            .finally(() => {
                isRefreshing = false
            })
    }
    return Promise.reject(err)
})

// 请求头：普通接口带 access token；refresh 接口必须带 refresh_token（与后端 RtKey 签发一致）
instance.interceptors.request.use((req) => {
    const url = req.url || ""
    if (url.includes("/users/refresh_token")) {
        const refreshToken = localStorage.getItem("refresh_token")
        if (refreshToken) {
            req.headers.Authorization = "Bearer " + refreshToken
        }
        return req
    }
    const token = localStorage.getItem("token")
    if (token) {
        req.headers.Authorization = "Bearer " + token
    }
    return req
}, (err) => {
    console.log(err)
    return Promise.reject(err)
})

export default instance