import React from 'react';
import { Tag, Typography } from 'antd';
import { CheckCircleFilled, SafetyCertificateOutlined } from '@ant-design/icons';
import WebookLoader from '@/components/webook-loader';

export type AiReviewPhase = 'reviewing' | 'success';

type AiReviewOverlayProps = {
    /** 是否显示遮罩（审核中与成功提示阶段均为 true） */
    open: boolean;
    phase: AiReviewPhase;
};

/**
 * 发表文章 AI 审核：全屏 WebookLoader + 明确「AI 审核中」；通过后同屏展示成功再跳转。
 */
const AiReviewOverlay: React.FC<AiReviewOverlayProps> = ({ open, phase }) => {
    if (!open) {
        return null;
    }

    const isSuccess = phase === 'success';

    return (
        <div
            className={`webook-route-loading-overlay webook-ai-review-overlay${isSuccess ? ' webook-ai-review-overlay--success' : ''}`}
            role={isSuccess ? 'alert' : 'progressbar'}
            {...(isSuccess ? {} : { 'aria-busy': true as const })}
            aria-label={isSuccess ? '审核通过，发表成功' : 'AI 审核中'}
        >
            <div className="webook-ai-review-panel">
                {isSuccess ? (
                    <>
                        <div className="webook-ai-review-success-icon" aria-hidden>
                            <CheckCircleFilled />
                        </div>
                        <Tag color="success" className="webook-ai-review-badge">
                            审核通过
                        </Tag>
                        <Typography.Title level={4} className="webook-ai-review-title">
                            发表成功
                        </Typography.Title>
                        <Typography.Paragraph type="secondary" className="webook-ai-review-desc">
                            内容已通过 AI 审核并发布，正在跳转到文章页…
                        </Typography.Paragraph>
                    </>
                ) : (
                    <>
                        <div className="webook-ai-review-icon" aria-hidden>
                            <SafetyCertificateOutlined />
                        </div>
                        <Tag color="processing" className="webook-ai-review-badge webook-ai-review-badge--pulse">
                            AI 审核中
                        </Tag>
                        <Typography.Title level={4} className="webook-ai-review-title">
                            正在审核您的内容
                        </Typography.Title>
                        <Typography.Paragraph type="secondary" className="webook-ai-review-desc">
                            正在检测标题与正文是否符合发布规范，长文或含图片时可能需要数十秒，请稍候
                        </Typography.Paragraph>
                        <div className="webook-ai-review-loader-wrap">
                            <WebookLoader />
                        </div>
                    </>
                )}
            </div>
        </div>
    );
};

export default AiReviewOverlay;
