import React, { useEffect, useMemo, useRef, useState } from 'react';
import { App, AutoComplete, Input } from 'antd';
import { SearchOutlined } from '@ant-design/icons';
import router from 'next/router';
import axios from '@/axios/axios';

type SearchOption = {
    value: string;
    label: React.ReactNode;
    id: number;
};

const TopSearch: React.FC = () => {
    const { message } = App.useApp();
    const [options, setOptions] = useState<SearchOption[]>([]);
    const [loading, setLoading] = useState(false);
    const [keyword, setKeyword] = useState('');
    const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
    const searchSeqRef = useRef(0);

    useEffect(() => {
        return () => {
            if (timerRef.current) {
                clearTimeout(timerRef.current);
                timerRef.current = undefined;
            }
            searchSeqRef.current += 1;
        };
    }, []);

    const onSearch = (text: string) => {
        const kw = text.trim();
        if (timerRef.current) {
            clearTimeout(timerRef.current);
            timerRef.current = undefined;
        }
        if (!kw) {
            searchSeqRef.current += 1;
            setOptions([]);
            setLoading(false);
            return;
        }
        timerRef.current = setTimeout(() => {
            const seq = ++searchSeqRef.current;
            setLoading(true);
            axios.post('/search', { expression: kw })
                .then((res) => {
                    if (seq !== searchSeqRef.current) return;
                    if (res.data?.code !== 0) {
                        setOptions([]);
                        message.error(res.data?.msg || '搜索失败');
                        return;
                    }
                    const list = (res.data?.data ?? []) as Array<{ id: number; title: string }>;
                    setOptions(list.slice(0, 8).map((it) => ({
                        value: it.title || `文章#${it.id}`,
                        id: it.id,
                        label: <span>{it.title || `文章#${it.id}`}</span>,
                    })));
                })
                .catch(() => {
                    if (seq !== searchSeqRef.current) return;
                    message.error('搜索失败');
                })
                .finally(() => {
                    if (seq === searchSeqRef.current) {
                        setLoading(false);
                    }
                });
        }, 250);
    };

    const onSelect = (_value: string, option: SearchOption) => {
        router.push(`/articles/view?id=${option.id}`);
    };

    const goSearchPage = (raw: string) => {
        const kw = raw.trim();
        if (!kw) {
            message.warning('请输入搜索关键词');
            return;
        }
        router.push(`/search?keyword=${encodeURIComponent(kw)}`);
    };

    const notFoundContent = useMemo(() => loading ? '搜索中...' : '无匹配文章', [loading]);

    return (
        <AutoComplete
            className="webook-top-search-autocomplete"
            style={{ width: '100%' }}
            options={options}
            value={keyword}
            onChange={setKeyword}
            onSearch={onSearch}
            onSelect={onSelect}
            notFoundContent={notFoundContent}
            popupMatchSelectWidth={false}
        >
            <Input
                className="webook-top-search"
                prefix={<SearchOutlined style={{ color: 'var(--wb-muted)' }} />}
                placeholder="搜索文章"
                allowClear
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                onPressEnter={(e) => goSearchPage((e.target as HTMLInputElement).value || keyword)}
            />
        </AutoComplete>
    );
};

export default TopSearch;

