import React, { useState, useEffect, useRef, useCallback } from 'react';
import {
  Layout, Card, Form, Input, InputNumber, Select, Switch, Button,
  message, Tabs, Table, Tag, Statistic, Row, Col, Space, Descriptions,
  Spin, Empty, Tooltip, Divider, Alert, Upload, Popconfirm, Collapse, Progress
} from 'antd';
import {
  SearchOutlined, CodeOutlined, LinkOutlined, GlobalOutlined,
  WarningOutlined, BugOutlined, DeleteOutlined,
  ReloadOutlined, HistoryOutlined, ThunderboltOutlined, SettingOutlined,
  UploadOutlined, DownloadOutlined
} from '@ant-design/icons';
import {
  startScan, getTaskResult, listTasks, deleteTask, exportResult,
  getConfig, updateConfig
} from './api/index';
import type { ScanResult, ScanRequest, ConfigType } from './api/index';
import api from './api/index';

const { Header, Content, Sider } = Layout;
const { TextArea } = Input;

const STATUS_COLORS: Record<number, string> = {
  200: '#52c41a', 201: '#52c41a', 204: '#52c41a',
  301: '#faad14', 302: '#faad14', 304: '#faad14',
  400: '#ff7a45', 401: '#f5222d', 403: '#f5222d',
  404: '#ff7a45', 500: '#f5222d', 502: '#f5222d', 503: '#f5222d',
};

const App: React.FC = () => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [tasks, setTasks] = useState<ScanResult[]>([]);
  const [currentTask, setCurrentTask] = useState<ScanResult | null>(null);
  const [activeTab, setActiveTab] = useState('scan');
  const [pollingId, setPollingId] = useState<ReturnType<typeof setInterval> | null>(null);
  const [loadingResult, setLoadingResult] = useState(false); // M10
  const pollCountRef = useRef(0); // M9
  const [cfg, setCfg] = useState<ConfigType | null>(null);
  const debounceTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => { loadTasks(); loadConfig(); }, []);

  // M9: 组件卸载时清理轮询定时器
  useEffect(() => {
    return () => { if (pollingId) clearInterval(pollingId); };
  }, [pollingId]);

  // H5: 防抖更新配置
  const debouncedUpdateConfig = useCallback((data: any) => {
    if (debounceTimer.current) clearTimeout(debounceTimer.current);
    debounceTimer.current = setTimeout(() => {
      updateConfig(data).catch(() => {});
    }, 500);
  }, []);

  const loadConfig = async () => {
    try { setCfg(await getConfig()); } catch { /* ignore */ }
  };

  // 提交扫描
  const handleScan = async (values: any) => {
    setLoading(true);
    try {
      // 处理批量URL
      const urlText = values.urls_text || '';
      const urls = urlText.split('\n').map((s: string) => s.trim()).filter(Boolean);
      
      const req: ScanRequest = {
        url: values.url || (urls[0] || ''),
        urls: urls.length > 0 ? urls : undefined,
        mode: values.mode ?? 2,
        status: values.status ?? 'all',
        crawl_depth: values.crawl_depth ?? 1,
        deep_crawl: values.crawl_depth > 1,
        ch: values.ch ?? 50,
        timeout: values.timeout ?? 30,
        fuzz_mode: values.fuzz_mode ?? 0,
        cookie: values.cookie || '',
        proxy: values.proxy || '',
        same_domain: values.same_domain !== false,
        exclude_external: values.exclude_external ?? true,
      };

      const resp = await startScan(req);
      message.success(`任务已创建: ${resp.task_id}，共 ${urls.length || 1} 个URL`);

      pollCountRef.current = 0; // M9: 重置计数器
      const MAX_POLLS = 300; // 最多轮询10分钟
      const id = setInterval(async () => {
        pollCountRef.current++;
        if (pollCountRef.current > MAX_POLLS) {
          clearInterval(id);
          setPollingId(null);
          message.warning('扫描超时，请稍后刷新查看结果');
          return;
        }
        try {
          const result = await getTaskResult(resp.task_id);
          // 实时更新 currentTask 以展示进度
          setCurrentTask(result);
          if (result.status === 'done' || result.status === 'error') {
            clearInterval(id);
            setPollingId(null);
            setTasks(prev => [result, ...prev.filter(t => t.task_id !== result.task_id)]);
            message.success('扫描完成！');
            setActiveTab('results');
          }
        } catch { /* ignore */ }
      }, 2000);
      setPollingId(id);
    } catch (err: any) {
      message.error(err?.response?.data?.error || '创建任务失败');
    } finally {
      setLoading(false);
    }
  };

  const loadTasks = async () => {
    try { setTasks(await listTasks()); } catch { /* ignore */ }
  };

  const handleExport = async (taskId: string, format: string) => {
    try {
      const blob = await exportResult(taskId, format);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      const ext = format === 'xlsx' ? 'xlsx' : format;
      a.download = `report.${ext}`;
      a.click();
      URL.revokeObjectURL(url);
      message.success('导出成功');
    } catch { message.error('导出失败'); }
  };

  const handleDelete = async (taskId: string) => {
    try {
      await deleteTask(taskId);
      setTasks(prev => prev.filter(t => t.task_id !== taskId));
      if (currentTask?.task_id === taskId) setCurrentTask(null);
      message.success('已删除');
    } catch { message.error('删除失败'); }
  };

  const [aiLoading, setAiLoading] = useState(false);
  const [aiResult, setAiResult] = useState<any>(null);

  const handleEnhance = async (taskId: string) => {
    setAiLoading(true);
    setAiResult(null);
    try {
      const resp = await api.post(`/enhance/${taskId}`);
      setAiResult(resp.data);
      if (resp.data.message) {
        message.info(resp.data.message);
      } else {
        message.success('AI分析完成!');
      }
    } catch (err: any) {
      message.error(err?.response?.data?.error || 'AI分析失败');
    } finally {
      setAiLoading(false);
    }
  };

  // URL文件导入
  const handleFileImport = (file: File) => {
    const reader = new FileReader();
    reader.onload = (e) => {
      const text = e.target?.result as string;
      form.setFieldsValue({ urls_text: text });
      message.success(`已导入 ${text.split('\n').filter(Boolean).length} 个URL`);
    };
    reader.readAsText(file);
    return false;
  };

  // 表格列
  const jsColumns = [
    { title: 'URL', dataIndex: 'url', key: 'url', ellipsis: true,
      render: (t: string) => <a href={t} target="_blank" rel="noopener noreferrer" style={{fontSize:12}}>{t}</a> },
    { title: '状态码', dataIndex: 'status', key: 'status', width: 80,
      render: (s: number) => <Tag color={s >= 200 && s < 300 ? 'green' : s < 400 ? 'gold' : 'red'}>{s}</Tag> },
    { title: '大小', dataIndex: 'size', key: 'size', width: 80,
      render: (s: number) => s > 1024 ? `${(s/1024).toFixed(1)}KB` : `${s}B` },
  ];

  const urlColumns = [
    { title: 'URL', dataIndex: 'url', key: 'url', ellipsis: true,
      render: (t: string) => <a href={t} target="_blank" rel="noopener noreferrer" style={{fontSize:12}}>{t}</a> },
    { title: '状态码', dataIndex: 'status', key: 'status', width: 80,
      render: (s: number) => s ? <Tag color={STATUS_COLORS[s] || '#999'}>{s || '-'}</Tag> : '-' },
    { title: '标题', dataIndex: 'title', key: 'title', width: 120, ellipsis: true,
      render: (t: string) => t ? <span style={{fontSize:11}}>{t}</span> : '-' },
    { title: '来源', dataIndex: 'source', key: 'source', ellipsis: true, width: 140,
      render: (t: string) => <Tooltip title={t}><span style={{fontSize:11,color:'#999'}}>{t?.split('/').pop() || '-'}</span></Tooltip> },
  ];

  const infoColumns = [
    { title: '类型', dataIndex: 'type', key: 'type', width: 80,
      render: (t: string) => {
        const colors: Record<string, string> = { phone: 'blue', email: 'cyan', idcard: 'orange', jwt: 'red', other: 'volcano' };
        return <Tag color={colors[t] || 'default'}>{t}</Tag>;
      }},
    { title: '值', dataIndex: 'value', key: 'value', ellipsis: true, render: (t: string) => <code style={{fontSize:11}}>{t}</code> },
    { title: '来源', dataIndex: 'source', key: 'source', ellipsis: true, width: 150,
      render: (t: string) => <span style={{fontSize:11,color:'#999'}}>{t?.split('/').pop()}</span> },
  ];

  const fuzzColumns = [
    { title: '类型', dataIndex: 'type', key: 'type', width: 60, render: (t: string) => <Tag>{t}</Tag> },
    { title: 'URL', dataIndex: 'url', key: 'url', ellipsis: true,
      render: (t: string) => <a href={t} target="_blank" rel="noopener noreferrer" style={{fontSize:12}}>{t}</a> },
    { title: '状态码', dataIndex: 'status', key: 'status', width: 80,
      render: (s: number) => <Tag color={STATUS_COLORS[s] || '#999'}>{s}</Tag> },
  ];

  // ===== 扫描表单 =====
  const scanForm = (
    <Card title={<><SearchOutlined /> 新建扫描任务</>} style={{ maxWidth: 800, margin: '0 auto' }}>
      <Form form={form} layout="vertical" onFinish={handleScan}
        initialValues={{ mode: 2, status: 'all', crawl_depth: 1, ch: 50, timeout: 30, fuzz_mode: 0, same_domain: true, exclude_external: true }}>
        
        <Form.Item name="url" label="单个URL（可选，与批量URL二选一或同时使用）">
          <Input placeholder="https://example.com" size="large" />
        </Form.Item>

        <Form.Item name="urls_text" label={
          <Space>批量URL（每行一个）
            <Upload accept=".txt,.csv" showUploadList={false} beforeUpload={handleFileImport}>
              <Button size="small" icon={<UploadOutlined />}>导入URL文件</Button>
            </Upload>
          </Space>
        }>
          <TextArea rows={4} placeholder={`https://example1.com\nhttps://example2.com\nhttps://example3.com`} />
        </Form.Item>

        <Divider plain>扫描参数</Divider>
        <Row gutter={16}>
          <Col span={6}>
            <Form.Item name="mode" label="扫描模式">
              <Select options={[
                { value: 1, label: '正常模式' }, { value: 2, label: '深入模式' }, { value: 3, label: '安全模式' }
              ]} />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item name="crawl_depth" label="爬取深度(层)">
              <Select options={[
                { value: 1, label: '1层（仅当前页）' }, { value: 2, label: '2层（链接+JS）' }, { value: 3, label: '3层（深度递归）' }
              ]} />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item name="ch" label="线程数">
              <InputNumber min={1} max={200} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
          <Col span={6}>
            <Form.Item name="timeout" label="超时(秒)">
              <InputNumber min={5} max={120} style={{ width: '100%' }} />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col span={8}>
            <Form.Item name="status" label="状态码过滤">
              <Select options={[
                { value: 'all', label: '全部' }, { value: '200', label: '仅200' }, { value: '200,403', label: '200,403' }
              ]} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item name="fuzz_mode" label="Fuzz模式">
              <Select options={[
                { value: 0, label: '关闭' }, { value: 1, label: '目录递减' }, { value: 2, label: '2级组合' }, { value: 3, label: '3级组合' }
              ]} />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item name="proxy" label="代理">
              <Input placeholder="http://127.0.0.1:8080" />
            </Form.Item>
          </Col>
        </Row>

        <Row gutter={16}>
          <Col span={8}>
            <Form.Item name="same_domain" label="同域过滤" valuePropName="checked">
              <Switch checkedChildren="开" unCheckedChildren="关" />
            </Form.Item>
          </Col>
          <Col span={8}>
            <Form.Item name="exclude_external" label="排除外站JS" valuePropName="checked">
              <Switch checkedChildren="开" unCheckedChildren="关" />
            </Form.Item>
          </Col>
        </Row>

        <Form.Item name="cookie" label="Cookie（可选）">
          <TextArea rows={2} placeholder="session=xxx; token=yyy" />
        </Form.Item>

        <Form.Item name="user_agent" label="User-Agent（可选，留空使用默认）">
          <Input placeholder={cfg?.user_agent || 'Mozilla/5.0 ...'} />
        </Form.Item>

        <Form.Item>
          <Button type="primary" htmlType="submit" loading={loading} icon={<ThunderboltOutlined />} size="large" block>
            开始扫描
          </Button>
        </Form.Item>
      </Form>
    </Card>
  );

  // ===== 规则配置面板 =====
  const rulesPanel = (
    <Card title={<><SettingOutlined /> 规则配置</>} style={{ maxWidth: 800, margin: '0 auto' }}>
      <Collapse items={[
        {
          key: 'js_find', label: 'JS提取规则',
          children: <TextArea rows={6} defaultValue={cfg?.js_find ? cfg.js_find.join('\n') : ''}
            placeholder="每行一个正则" onChange={(e) => debouncedUpdateConfig({ js_find: e.target.value.split('\n').filter(Boolean) } as any)} />
        },
        {
          key: 'url_find', label: 'URL提取规则',
          children: <TextArea rows={8} defaultValue={cfg?.url_find ? cfg.url_find.join('\n') : ''}
            placeholder="每行一个正则" onChange={(e) => debouncedUpdateConfig({ url_find: e.target.value.split('\n').filter(Boolean) } as any)} />
        },
        {
          key: 'info_phone', label: '敏感信息-手机号',
          children: <TextArea rows={2} defaultValue={cfg?.info_find?.phone?.join('\n') || '(?:86)?1[3-9]\\d{9}'}
            placeholder="正则" onChange={(e) => debouncedUpdateConfig({ info_find: { ...cfg?.info_find, phone: e.target.value.split('\n').filter(Boolean) } } as any)} />
        },
        {
          key: 'info_other', label: '敏感信息-其他(密码/AccessKey等)',
          children: <TextArea rows={3} defaultValue={cfg?.info_find?.other?.join('\n') || ''}
            placeholder="正则" onChange={(e) => debouncedUpdateConfig({ info_find: { ...cfg?.info_find, other: e.target.value.split('\n').filter(Boolean) } } as any)} />
        },
        {
          key: 'domain_bl', label: '域名黑名单（排除CDN等）',
          children: <TextArea rows={4} defaultValue={cfg?.domain_blacklist?.join('\n') || ''}
            placeholder="每行一个域名" onChange={(e) => debouncedUpdateConfig({ domain_blacklist: e.target.value.split('\n').filter(Boolean) } as any)} />
        },
        {
          key: 'js_fuzz', label: 'JS Fuzz字典',
          children: <TextArea rows={6} defaultValue={cfg?.js_fuzz_dict?.join('\n') || ''}
            placeholder="每行一个JS文件名" onChange={(e) => debouncedUpdateConfig({ js_fuzz_dict: e.target.value.split('\n').filter(Boolean) } as any)} />
        },
      ]} />
      <Divider />
      <Button icon={<ReloadOutlined />} onClick={loadConfig}>刷新配置</Button>
    </Card>
  );

  // ===== 结果展示 =====
  const resultsView = currentTask ? (
    <div>
      <Card style={{ marginBottom: 16 }}>
        <Row gutter={16}>
          <Col span={5}><Statistic title="JS文件" value={currentTask.stats?.total_js_files || currentTask.js_files?.length || 0} prefix={<CodeOutlined />} /></Col>
          <Col span={5}><Statistic title="URL" value={currentTask.stats?.total_urls || currentTask.urls?.length || 0} prefix={<LinkOutlined />} /></Col>
          <Col span={5}><Statistic title="子域名" value={currentTask.stats?.total_subdomains || currentTask.subdomains?.length || 0} prefix={<GlobalOutlined />} /></Col>
          <Col span={5}><Statistic title="敏感信息" value={currentTask.stats?.total_infos || currentTask.infos?.length || 0} prefix={<WarningOutlined />} /></Col>
          <Col span={4}><Statistic title="Fuzz" value={currentTask.stats?.total_fuzz || currentTask.fuzz_results?.length || 0} prefix={<BugOutlined />} /></Col>
        </Row>
        {currentTask.stats?.url_categories && Object.keys(currentTask.stats.url_categories).length > 0 && (
          <div style={{ marginTop: 12, display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <span style={{ fontSize: 12, color: '#999' }}>URL分类: </span>
            {Object.entries(currentTask.stats.url_categories).sort(([,a],[,b]) => b-a).map(([cat, count]) => (
              <Tag key={cat} color={
                cat === '端口' ? 'red' : cat === '路径' ? 'blue' : cat === '参数' ? 'orange' : cat === '域名' ? 'purple' : 'default'
              }>{cat}: {count as number}</Tag>
            ))}
          </div>
        )}
        <Divider />
        <Descriptions size="small" column={4}>
          <Descriptions.Item label="目标">{currentTask.url}</Descriptions.Item>
          <Descriptions.Item label="状态"><Tag color={currentTask.status === 'done' ? 'green' : 'red'}>{currentTask.status}</Tag></Descriptions.Item>
          <Descriptions.Item label="耗时">{currentTask.stats?.duration || '-'}</Descriptions.Item>
          <Descriptions.Item label="任务ID" span={1}>{currentTask.task_id}</Descriptions.Item>
        </Descriptions>
        <Space style={{ marginTop: 8 }}>
          <Button size="small" icon={<DownloadOutlined />} onClick={() => handleExport(currentTask.task_id, 'json')}>JSON</Button>
          <Button size="small" icon={<DownloadOutlined />} onClick={() => handleExport(currentTask.task_id, 'csv')}>CSV</Button>
          <Button size="small" icon={<DownloadOutlined />} onClick={() => handleExport(currentTask.task_id, 'xlsx')}>Excel</Button>
          <Button size="small" icon={<DownloadOutlined />} onClick={() => handleExport(currentTask.task_id, 'html')}>HTML</Button>
          <Divider type="vertical" />
          <Button size="small" type="primary" ghost icon={<ThunderboltOutlined />} 
            loading={aiLoading} onClick={() => handleEnhance(currentTask.task_id)}>
            AI增强
          </Button>
        </Space>

        {aiResult && !aiResult.message && (
          <Alert type="success" message="AI分析完成" description={
            <div>
              <p>{aiResult.summary}</p>
              {aiResult.suggestions?.length > 0 && (
                <div style={{ marginTop: 8 }}>
                  <strong>提炼规则建议 ({aiResult.suggestions.length}条):</strong>
                  {aiResult.suggestions.map((s: any, i: number) => (
                    <Tag key={i} color="blue" style={{ margin: 2 }}>
                      [{s.category}] {s.description} (置信度:{s.confidence}%)
                    </Tag>
                  ))}
                </div>
              )}
            </div>
          } showIcon style={{ marginTop: 12 }} />
        )}
      </Card>

      <Card>
        <Tabs defaultActiveKey="js" items={[
          { key: 'js', label: <span><CodeOutlined /> JS ({currentTask.js_files?.length || 0})</span>,
            children: <Table dataSource={currentTask.js_files?.map((j: any, i: number) => ({ ...j, key: i })) || []}
              columns={jsColumns} size="small" pagination={{ pageSize: 15 }} scroll={{ x: 800 }} /> },
          { key: 'urls', label: <span><LinkOutlined /> URL ({currentTask.urls?.length || 0})</span>,
            children: <Table dataSource={currentTask.urls?.map((u: any, i: number) => ({ ...u, key: i })) || []}
              columns={urlColumns} size="small" pagination={{ pageSize: 15 }} scroll={{ x: 800 }} /> },
          { key: 'subdomains', label: <span><GlobalOutlined /> 子域名 ({currentTask.subdomains?.length || 0})</span>,
            children: <div style={{ maxHeight: 500, overflow: 'auto' }}>
              {currentTask.subdomains?.map((s: string, i: number) => (<Tag key={i} color="blue" style={{ margin: 4, fontSize: 12 }}>{s}</Tag>))}
              {!currentTask.subdomains?.length && <Empty description="未发现子域名" />}
            </div> },
          { key: 'info', label: <span><WarningOutlined /> 敏感信息 ({currentTask.infos?.length || 0})</span>,
            children: <>
              {currentTask.infos?.length ? <Alert message={`发现 ${currentTask.infos.length} 条敏感信息`} type="warning" showIcon style={{ marginBottom: 12 }} /> : <Empty description="未发现敏感信息" />}
              {currentTask.infos?.length ? <Table dataSource={currentTask.infos?.map((item: any, idx: number) => ({ ...item, key: idx })) || []}
                columns={infoColumns} size="small" pagination={{ pageSize: 15 }} /> : null}
            </> },
          { key: 'fuzz', label: <span><BugOutlined /> Fuzz ({currentTask.fuzz_results?.length || 0})</span>,
            children: <Table dataSource={currentTask.fuzz_results?.map((f: any, i: number) => ({ ...f, key: i })) || []}
              columns={fuzzColumns} size="small" pagination={{ pageSize: 15 }} scroll={{ x: 600 }} /> },
        ]} />
      </Card>
    </div>
  ) : pollingId ? (
    <Card style={{ textAlign: 'center', padding: 60 }}>
      <Spin size="large" tip="正在扫描中..." />
      <Progress percent={Math.round((currentTask as unknown as ScanResult)?.stats?.progress || 0)} size="small" style={{ maxWidth: 400, margin: '16px auto' }} />
    </Card>
  ) : loadingResult ? (
    <Card style={{ textAlign: 'center', padding: 60 }}><Spin size="large" tip="正在加载结果..." /></Card>
  ) : (
    <Empty description="请先创建扫描任务" />
  );

  // ===== 任务历史 =====
  const historyView = (
    <Card title={<><HistoryOutlined /> 任务历史</>} extra={
      <Space>
        <Input.Search placeholder="搜索URL" allowClear style={{width:200}} onSearch={async (v) => {
          try { setTasks(await listTasks(v ? {q:v} : undefined)); } catch {}
        }} />
        <Button icon={<ReloadOutlined />} onClick={loadTasks}>刷新</Button>
      </Space>
    }>
      <Table dataSource={tasks.map((t: any, i: number) => ({ ...t, key: i }))}
        columns={[
          { title: '任务ID', dataIndex: 'task_id', key: 'task_id', width: 180, ellipsis: true },
          { title: '目标', dataIndex: 'url', key: 'url', ellipsis: true },
          { title: '状态', dataIndex: 'status', key: 'status', width: 80,
            render: (s: string) => <Tag color={s === 'done' ? 'green' : s === 'running' ? 'blue' : 'red'}>{s}</Tag> },
          { title: 'JS', dataIndex: ['stats', 'total_js_files'], key: 'js', width: 50, render: (v: number) => v || 0 },
          { title: 'URL', dataIndex: ['stats', 'total_urls'], key: 'urls', width: 50, render: (v: number) => v || 0 },
          { title: '耗时', dataIndex: ['stats', 'duration'], key: 'dur', width: 100 },
          { title: '进度', key: 'progress', width: 120,
            render: (_: any, r: ScanResult) => r.status === 'running'
              ? <Progress percent={Math.round(r.stats?.progress || 0)} size="small" style={{ minWidth: 100 }} />
              : <span style={{ color: '#999', fontSize: 12 }}>-</span> },
          { title: '时间', dataIndex: 'start_time', key: 'time', width: 160,
            render: (t: string) => t ? new Date(t).toLocaleString() : '-' },
          { title: '操作', key: 'actions', width: 220,
            render: (_: any, r: ScanResult) => (
              <Space>
                <Button size="small" onClick={async () => { 
                  setLoadingResult(true); // M10
                  setActiveTab('results');
                  const full = await getTaskResult(r.task_id); 
                  setCurrentTask(full); 
                  setLoadingResult(false);
                }} disabled={r.status !== 'done'}>查看</Button>
                <Button size="small" icon={<DownloadOutlined />} onClick={() => handleExport(r.task_id, 'json')} disabled={r.status !== 'done'}>导出</Button>
                <Popconfirm title="确定删除?" onConfirm={() => handleDelete(r.task_id)}>
                  <Button size="small" danger icon={<DeleteOutlined />} />
                </Popconfirm>
              </Space>
            )
          },
        ]}
        size="small" pagination={{ pageSize: 15 }}
        locale={{ emptyText: <Empty description="暂无任务，重启后历史数据仍保留" /> }}
      />
    </Card>
  );

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Header style={{ display: 'flex', alignItems: 'center', background: '#001529', padding: '0 24px' }}>
        <div style={{ color: '#fff', fontSize: 18, fontWeight: 'bold', display: 'flex', alignItems: 'center', gap: 8 }}>
          <SearchOutlined /> JS Toolkit
        </div>
        <div style={{ color: '#ffffff80', fontSize: 13, marginLeft: 12 }}>URLFinder + JSFinder 融合平台</div>
      </Header>
      <Layout>
        <Sider width={200} style={{ background: '#fff', borderRight: '1px solid #f0f0f0' }}>
          <Tabs activeKey={activeTab} onChange={setActiveTab} tabPosition="left"
            items={[
              { key: 'scan', label: '新建扫描', icon: <SearchOutlined /> },
              { key: 'results', label: '扫描结果', icon: <CodeOutlined /> },
              { key: 'history', label: '任务历史', icon: <HistoryOutlined /> },
              { key: 'rules', label: '规则配置', icon: <SettingOutlined /> },
            ]}
            style={{ height: '100%', paddingTop: 16 }} />
        </Sider>
        <Content style={{ padding: 24, background: '#f0f2f5' }}>
          {activeTab === 'scan' && scanForm}
          {activeTab === 'results' && resultsView}
          {activeTab === 'history' && historyView}
          {activeTab === 'rules' && rulesPanel}
        </Content>
      </Layout>
    </Layout>
  );
};

export default App;