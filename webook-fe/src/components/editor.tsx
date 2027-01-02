import '@wangeditor/editor/dist/css/style.css' // 引入 css
import React, { useState, useEffect, useRef } from 'react'
import { Editor, Toolbar } from '@wangeditor/editor-for-react'
import { IDomEditor, IEditorConfig, IToolbarConfig } from '@wangeditor/editor'
import { App } from 'antd'
import axios from '@/axios/axios'

interface Props {
    html: any,
    setHtmlFn: any
}

const ALLOWED_IMAGE_TYPES = new Set([
    'image/png',
    'image/jpeg',
    'image/gif',
    'image/webp',
])
const MAX_IMAGE_BYTES = 5 * 1024 * 1024

function resolveUploadedImageUrl(rawUrl: string): string {
    const trimmed = rawUrl.trim()
    if (/^https?:\/\//i.test(trimmed)) {
        return trimmed
    }
    const base = (axios.defaults.baseURL || '').replace(/\/+$/, '')
    const path = trimmed.startsWith('/') ? trimmed : `/${trimmed}`
    return `${base}${path}`
}

function WangEditor(props: Props) {
    const { message } = App.useApp()
    const messageRef = useRef(message)
    useEffect(() => {
        messageRef.current = message
    }, [message])

    // editor 实例
    const [editor, setEditor] = useState<IDomEditor | null>(null)

    // 编辑器内容
    const { html, setHtmlFn } = props

    // 隐藏视频上传，避免未配置视频上传地址报错
    const toolbarConfig: Partial<IToolbarConfig> = {
        excludeKeys: ['group-video'],
    }

    const editorConfig: Partial<IEditorConfig> = {
        placeholder: '请输入内容...',
        MENU_CONF: {
            uploadImage: {
                maxFileSize: MAX_IMAGE_BYTES,
                allowedFileTypes: Array.from(ALLOWED_IMAGE_TYPES),
                async customUpload(file: File, insertFn: (url: string, alt: string, href: string) => void) {
                    if (!ALLOWED_IMAGE_TYPES.has(file.type)) {
                        messageRef.current.error('仅支持 PNG、JPEG、GIF、WebP 格式图片')
                        return
                    }
                    if (file.size > MAX_IMAGE_BYTES) {
                        messageRef.current.error('图片大小不能超过 5MB')
                        return
                    }
                    const formData = new FormData()
                    formData.append('file', file)
                    try {
                        const res = await axios.post('/articles/upload_image', formData)
                        const rawUrl = res.data?.data?.url
                        if (res.data?.code === 0 && typeof rawUrl === 'string' && rawUrl.trim()) {
                            const fullUrl = resolveUploadedImageUrl(rawUrl)
                            const alt = file.name.replace(/["<>]/g, '') || 'image'
                            insertFn(fullUrl, alt, '')
                            return
                        }
                        messageRef.current.error(res.data?.msg || '图片上传失败')
                    } catch {
                        messageRef.current.error('图片上传失败，请稍后重试')
                    }
                },
            },
        },
    }

    // 及时销毁 editor ，重要！
    useEffect(() => {
        return () => {
            if (editor == null) return
            editor.destroy()
            setEditor(null)
        }
    }, [editor])

    return (
        <div className="webook-editor-shell webook-editor-shell-tall" style={{ zIndex: 100 }}>
            <Toolbar
                editor={editor}
                defaultConfig={toolbarConfig}
                mode="default"
                style={{ borderBottom: 'none' }}
            />
            <div className="webook-editor-core-wrap">
                <Editor
                    defaultConfig={editorConfig}
                    value={html}
                    onCreated={setEditor}
                    onChange={(ed) => setHtmlFn(ed.getHtml())}
                    mode="default"
                    style={{ height: '100%', overflowY: 'hidden' }}
                />
            </div>
        </div>
    )
}
export default WangEditor