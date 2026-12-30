import axios from "axios";

const apiBase =
    (typeof process !== "undefined" && process.env.NEXT_PUBLIC_API_BASE
        ? process.env.NEXT_PUBLIC_API_BASE.replace(/\/+$/, "")
        : "") || "http://localhost:8080";

const instance = axios.create({
    baseURL: apiBase,
    withCredentials: true,
});

function getOrCreateVisitorId(): string {
    if (typeof window === "undefined") return "";
    const key = "webook_visitor_id";
    let vid = localStorage.getItem(key);
    if (!vid) {
        vid =
            "v_" +
            Math.random().toString(36).slice(2, 10) +
            "_" +
            Date.now().toString(36);
        localStorage.setItem(key, vid);
    }
    return vid;
}

let isRefreshing = false;
let pendingRequests: Array<(token: string) => void> = [];

const subscribeTokenRefresh = (cb: (token: string) => void) => {
    pendingRequests.push(cb);
};

const onRefreshed = (token: string) => {
    pendingRequests.forEach((cb) => cb(token));
    pendingRequests = [];
};

instance.interceptors.response.use(
    function (resp) {
        const newToken = resp.headers["x-jwt-token"];
        const newRefreshToken = resp.headers["x-refresh-token"];
        if (newToken) {
            localStorage.setItem("token", newToken);
        }
        if (newRefreshToken) {
            localStorage.setItem("refresh_token", newRefreshToken);
        }
        return resp;
    },
    (err) => {
        const originalRequest = err.config;
        if (err.response?.status === 401 && !originalRequest?._retry) {
            const storedRefresh =
                typeof window !== "undefined" ? localStorage.getItem("refresh_token") : null;
            if (originalRequest?.url?.includes("/users/refresh_token") || !storedRefresh) {
                if (typeof window !== "undefined") {
                    localStorage.removeItem("token");
                    localStorage.removeItem("refresh_token");
                    window.location.href = "/users/login";
                }
                return Promise.reject(err);
            }
            if (isRefreshing) {
                return new Promise((resolve) => {
                    subscribeTokenRefresh((token: string) => {
                        originalRequest._retry = true;
                        originalRequest.headers.Authorization = "Bearer " + token;
                        resolve(instance(originalRequest));
                    });
                });
            }
            originalRequest._retry = true;
            isRefreshing = true;
            return instance
                .post("/users/refresh_token")
                .then((resp) => {
                    const token =
                        resp.headers["x-jwt-token"] || localStorage.getItem("token") || "";
                    if (!token) {
                        throw new Error("refresh token failed");
                    }
                    onRefreshed(token);
                    originalRequest.headers.Authorization = "Bearer " + token;
                    return instance(originalRequest);
                })
                .catch((refreshErr) => {
                    localStorage.removeItem("token");
                    localStorage.removeItem("refresh_token");
                    window.location.href = "/users/login";
                    return Promise.reject(refreshErr);
                })
                .finally(() => {
                    isRefreshing = false;
                });
        }
        return Promise.reject(err);
    },
);

instance.interceptors.request.use(
    (req) => {
        const vid = getOrCreateVisitorId();
        if (vid) {
            req.headers["X-Visitor-Id"] = vid;
        }
        const url = req.url || "";
        if (url.includes("/users/refresh_token")) {
            const refreshToken = localStorage.getItem("refresh_token");
            if (refreshToken) {
                req.headers.Authorization = "Bearer " + refreshToken;
            }
            return req;
        }
        const token = localStorage.getItem("token");
        if (token) {
            req.headers.Authorization = "Bearer " + token;
        }
        return req;
    },
    (err) => Promise.reject(err),
);

export default instance;
