import '@wangeditor/editor/dist/css/style.css' // 引入 css
import React, { useState, useEffect } from 'react'
import { Editor, Toolbar } from '@wangeditor/editor-for-react'
import { IDomEditor, IEditorConfig, IToolbarConfig } from '@wangeditor/editor'

interface Props {
    html: any,
    setHtmlFn: any
}

function WangEditor(props: Props) {
    // editor 实例
    const [editor, setEditor] = useState<IDomEditor | null>(null)   // TS 语法
    // const [editor, setEditor] = useState(null)                   // JS 语法

    // 编辑器内容
    const {html, setHtmlFn} = props


    // 模拟 ajax 请求，异步设置 html
    // useEffect(() => {
    //     setTimeout(() => {
    //         setHtml('<p>hello world</p>')
    //     }, 1500)
    // }, [])

    // 无后端图床时隐藏视频上传，避免与图片相同的「未配置上传地址」报错
    const toolbarConfig: Partial<IToolbarConfig> = {
        excludeKeys: ['group-video'],
    }

    // 图片：未配置 server 时，大于 base64LimitSize 的文件会报错。
    // 这里用 customUpload 走本地 Data URL 写入 HTML，保存/发表时随正文一起提交（适合演示与小图）。
    // 生产环境更常见：选图 → 调接口或直传 OSS → 得到公网 URL → insertFn(url) → 正文里只存 URL。
    const editorConfig: Partial<IEditorConfig> = {
        placeholder: '请输入内容...',
        MENU_CONF: {
            uploadImage: {
                maxFileSize: 8 * 1024 * 1024, // 8MB，避免误选超大图拖垮页面
                async customUpload(file: File, insertFn: (url: string, alt: string, href: string) => void) {
                    const reader = new FileReader()
                    reader.onload = () => {
                        const url = reader.result
                        if (typeof url === 'string') {
                            const alt = file.name.replace(/["<>]/g, '') || 'image'
                            insertFn(url, alt, '')
                        }
                    }
                    reader.onerror = () => {
                        console.error('图片读取失败')
                    }
                    reader.readAsDataURL(file)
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