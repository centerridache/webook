import dynamic from 'next/dynamic';
import { Alert, App, Button, Card, Form, Input, Select, Space, Spin, Tag, Typography } from 'antd';
import AiReviewOverlay, { type AiReviewPhase } from '@/components/ai-review-overlay';
import { useCallback, useEffect, useState } from 'react';
import axios from '@/axios/axios';
import { useRouter } from 'next/router';
import SiteShell from '@/components/site-shell';
import { EditOutlined, PlusOutlined, SaveOutlined, SendOutlined, TagOutlined } from '@ant-design/icons';

const WangEditor = dynamic(() => import('../../components/editor'), { ssr: false });

interface TagOption {
    id: number;
    name: string;
}

function Page() {
    const router = useRouter();
    const { message } = App.useApp();
    const [form] = Form.useForm();
    const [html, setHtml] = useState<string | undefined>();
    const [pageLoading, setPageLoading] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [reviewOverlayOpen, setReviewOverlayOpen] = useState(false);
    const [reviewPhase, setReviewPhase] = useState<AiReviewPhase>('reviewing');
    const [reviewMsg, setReviewMsg] = useState('');

    // 标签状态（对接 tag 微服务）
    const [tagOptions, setTagOptions] = useState<TagOption[]>([]);
    const [selectedTagIds, setSelectedTagIds] = useState<number[]>([]);
    const [newTagName, setNewTagName] = useState('');
    const [creatingTag, setCreatingTag] = useState(false);

    const rawId = router.query.id;
    const artID =
        typeof rawId === 'string' ? rawId : Array.isArray(rawId) ? rawId[0] : undefined;

    useEffect(() => {
        axios
            .get('/tags/list')
            .then((res) => {
                if (res.data?.code === 0 && Array.isArray(res.data?.data)) {
                    setTagOptions(res.data.data);
                }
            })
            .catch(() => {
                // tag 微服务未启动时静默降级，不影响文章编辑与发布
            });
    }, []);

    const syncArticleTags = useCallback(
        async (targetArticleId: number) => {
            if (!targetArticleId || targetArticleId <= 0) return;
            try {
                await axios.post('/tags/attach', {
                    biz: 'article',
                    biz_id: targetArticleId,
                    tids: selectedTagIds,
                });
            } catch {
                // 标签服务未启动时不阻塞发文主流程
            }
        },
        [selectedTagIds],
    );

    const handleCreateTag = () => {
        const name = newTagName.trim();
        if (!name) return;
        setCreatingTag(true);
        axios
            .post('/tags/create', { name })
            .then((res) => {
                if (res.data?.code === 0 && res.data?.data?.id) {
                    const created = res.data.data as TagOption;
                    setTagOptions((prev) =>
                        prev.some((x) => x.id === created.id) ? prev : [...prev, created],
                    );
                    setSelectedTagIds((prev) =>
                        prev.includes(created.id) ? prev : [...prev, created.id].slice(0, 8),
                    );
                    setNewTagName('');
                    message.success(`已添加标签 #${created.name}`);
                    return;
                }
                message.warning(res.data?.msg || '标签服务暂不可用');
            })
            .catch(() => message.warning('标签服务暂未启动'))
            .finally(() => setCreatingTag(false));
    };

    const onFinish = (values: { title: string }) => {
        const payload: { title: string; content?: string; id?: number } = {
            title: values.title,
            content: html,
        };
        if (artID) {
            payload.id = parseInt(artID, 10);
        }
        setSubmitting(true);
        axios
            .post('/articles/edit', payload)
            .then(async (res) => {
                if (res.status !== 200) {
                    message.error(res.statusText || '保存失败');
                    return;
                }
                if (res.data?.code === 0) {
                    const savedId = Number(res.data?.data || payload.id || 0);
                    if (savedId > 0) {
                        await syncArticleTags(savedId);
                    }
                    message.success('已保存');
                    router.push('/articles/list');
                    return;
                }
                message.error(res.data?.msg || '保存失败');
            })
            .catch(() => message.error('网络异常，保存失败'))
            .finally(() => setSubmitting(false));
    };

    const publish = () => {
        const title = form.getFieldValue('title');
        if (!title?.trim()) {
            message.warning('请先填写标题');
            return;
        }
        const payload: { title: string; content?: string; id?: number } = {
            title: title.trim(),
            content: html,
        };
        if (artID) {
            payload.id = parseInt(artID, 10);
        }
        setReviewPhase('reviewing');
        setReviewOverlayOpen(true);
        setReviewMsg('');
        axios
            .post('/articles/publish', payload)
            .then(async (res) => {
                if (res.status !== 200) {
                    message.error(res.statusText || '发表失败');
                    setReviewOverlayOpen(false);
                    return;
                }
                if (res.data?.code === 0) {
                    const articleId = Number(res.data.data);
                    if (articleId > 0) {
                        await syncArticleTags(articleId);
                    }
                    setReviewPhase('success');
                    window.setTimeout(() => {
                        setReviewOverlayOpen(false);
                        router.push(`/articles/view?id=${articleId}`);
                    }, 1600);
                    return;
                }
                if (res.data?.code === 4) {
                    const msg = res.data?.msg || '审核未通过，请修改后重试';
                    setReviewMsg(msg);
                    setReviewOverlayOpen(false);
                    message.warning('审核未通过，请根据提示修改内容');
                    return;
                }
                message.error(res.data?.msg || '发表失败');
                setReviewOverlayOpen(false);
            })
            .catch(() => {
                message.error('网络异常，发表失败');
                setReviewOverlayOpen(false);
            });
    };

    useEffect(() => {
        if (!artID) {
            return;
        }
        let cancelled = false;
        setPageLoading(true);
        axios
            .get(`/articles/detail/${artID}`)
            .then((res) => res.data)
            .then((body) => {
                if (cancelled) return;
                if (body?.code !== 0 || !body?.data) {
                    message.error(body?.msg || '加载文章失败');
                    return;
                }
                const d = body.data;
                form.setFieldsValue(d);
                setHtml(d.content ?? '');
            })
            .catch(() => {
                if (!cancelled) {
                    message.error('加载文章失败');
                }
            })
            .finally(() => {
                if (!cancelled) {
                    setPageLoading(false);
                }
            });

        axios
            .post('/tags/biz', { biz: 'article', biz_id: parseInt(artID, 10) })
            .then((res) => {
                if (cancelled) return;
                if (res.data?.code === 0 && Array.isArray(res.data?.data)) {
                    const attached = res.data.data as TagOption[];
                    setSelectedTagIds(attached.map((t) => t.id));
                }
            })
            .catch(() => {});

        return () => {
            cancelled = true;
        };
    }, [form, artID, message]);

    return (
        <SiteShell maxWidth={840} showWrite={false}>
            <div className="webook-edit-page">
                <section className="webook-edit-hero" aria-label="创作说明">
                    <div className="webook-edit-hero-inner">
                        <div className="webook-edit-hero-icon" aria-hidden>
                            <EditOutlined />
                        </div>
                        <div className="webook-edit-hero-copy">
                            <div className="webook-edit-hero-heading">
                                <Typography.Title level={4} className="webook-edit-hero-title">
                                    {artID ? '继续完善你的文章' : '开始一篇新文章'}
                                </Typography.Title>
                                <Tag color={artID ? 'processing' : 'success'} className="webook-edit-mode-tag">
                                    {artID ? '编辑中' : '新建'}
                                </Tag>
                            </div>
                            <Typography.Paragraph type="secondary" className="webook-edit-hero-desc">
                                富文本排版、自定义专栏标签与插图，可先保存草稿再发表；发表后同步展示于你的作者公开主页。
                            </Typography.Paragraph>
                        </div>
                        <Button className="webook-edit-back-btn" onClick={() => router.push('/articles/list')}>
                            返回列表
                        </Button>
                    </div>
                </section>

                <Spin spinning={pageLoading}>
                    <Card className="webook-page-card webook-edit-card" bordered={false}>
                        <Form form={form} layout="vertical" className="webook-edit-form" onFinish={onFinish}>
                            {reviewMsg ? (
                                <Alert
                                    type="warning"
                                    showIcon
                                    closable
                                    onClose={() => setReviewMsg('')}
                                    style={{ marginBottom: 16 }}
                                    message="审核未通过"
                                    description={reviewMsg}
                                />
                            ) : null}
                            <Form.Item
                                name="title"
                                label={<span className="webook-edit-label">标题</span>}
                                rules={[{ required: true, message: '请输入标题' }]}
                            >
                                <Input
                                    size="large"
                                    className="webook-edit-title-input"
                                    placeholder="给文章起一个清晰的标题"
                                    maxLength={200}
                                    showCount
                                />
                            </Form.Item>
                            <Form.Item
                                label={
                                    <Space size={6}>
                                        <TagOutlined />
                                        <span className="webook-edit-label">文章标签（可选，最多 8 个）</span>
                                    </Space>
                                }
                            >
                                <Space.Compact style={{ width: '100%' }}>
                                    <Select
                                        mode="multiple"
                                        allowClear
                                        maxCount={8}
                                        style={{ flex: 1 }}
                                        placeholder="选择已有标签，或在右侧新建标签"
                                        value={selectedTagIds}
                                        onChange={(vals: number[]) => setSelectedTagIds(vals.slice(0, 8))}
                                        options={tagOptions.map((t) => ({
                                            value: t.id,
                                            label: `# ${t.name}`,
                                        }))}
                                    />
                                    <Input
                                        style={{ width: 170 }}
                                        maxLength={24}
                                        placeholder="输入新标签名"
                                        value={newTagName}
                                        onChange={(e) => setNewTagName(e.target.value)}
                                        onPressEnter={(e) => {
                                            e.preventDefault();
                                            handleCreateTag();
                                        }}
                                    />
                                    <Button icon={<PlusOutlined />} loading={creatingTag} onClick={handleCreateTag}>
                                        新建
                                    </Button>
                                </Space.Compact>
                            </Form.Item>
                            <Form.Item
                                label={<span className="webook-edit-label">正文</span>}
                                required
                                className="webook-edit-body-field"
                            >
                                <WangEditor html={html} setHtmlFn={setHtml} />
                            </Form.Item>
                            <div className="webook-edit-footer">
                                <Space wrap size="middle">
                                    <Button
                                        type="default"
                                        htmlType="submit"
                                        icon={<SaveOutlined />}
                                        loading={submitting}
                                        size="large"
                                        className="webook-edit-btn-save"
                                    >
                                        保存草稿
                                    </Button>
                                    <Button
                                        type="primary"
                                        icon={<SendOutlined />}
                                        onClick={publish}
                                        loading={reviewOverlayOpen}
                                        disabled={reviewOverlayOpen || submitting}
                                        size="large"
                                        className="wb-btn wb-btn--write"
                                    >
                                        发表文章
                                    </Button>
                                </Space>
                            </div>
                        </Form>
                    </Card>
                </Spin>
            </div>
            <AiReviewOverlay open={reviewOverlayOpen} phase={reviewPhase} />
        </SiteShell>
    );
}

export default Page;
