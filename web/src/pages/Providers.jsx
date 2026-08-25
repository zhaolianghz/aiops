import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Modal, Form, Input, Select, Switch, message, Tooltip, Tabs, List } from 'antd'
import {
  PlusOutlined, DeleteOutlined, ApiOutlined, StarOutlined,
  StarFilled, ToolOutlined, BulbOutlined,
} from '@ant-design/icons'
import { get, post, patch, del } from '../api'

const TYPE_PRESETS = {
  openai:    { label: 'OpenAI',     defaultEndpoint: 'https://api.openai.com/v1',    defaultModel: 'gpt-4o-mini' },
  anthropic: { label: 'Anthropic',  defaultEndpoint: 'https://api.anthropic.com/v1', defaultModel: 'claude-3-5-sonnet-latest' },
  deepseek:  { label: 'DeepSeek',   defaultEndpoint: 'https://api.deepseek.com/v1',  defaultModel: 'deepseek-chat' },
  qwen:      { label: '通义千问',   defaultEndpoint: 'https://dashscope.aliyuncs.com/compatible-mode/v1', defaultModel: 'qwen-plus' },
  ollama:    { label: 'Ollama（本地）', defaultEndpoint: 'http://localhost:11434/v1', defaultModel: 'llama3.1' },
  custom:    { label: '自定义 OpenAI 兼容', defaultEndpoint: '', defaultModel: '' },
}

export default function Providers() {
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [tab, setTab] = useState('providers')
  const [workOrders, setWorkOrders] = useState([])
  const [woOpen, setWoOpen] = useState(false)
  const [woForm] = Form.useForm()

  async function load() {
    setLoading(true)
    try {
      const [ps, ws] = await Promise.all([get('/providers'), get('/work-orders')])
      setData(ps || [])
      setWorkOrders(ws || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  async function onCreate() {
    const v = await form.validateFields()
    await post('/providers', v)
    message.success('已创建服务商')
    setOpen(false); form.resetFields(); load()
  }

  async function onTest(r) {
    try {
      const res = await post(`/providers/${r.id}/test`, {})
      message.success('连通成功：' + (res.reply || '').slice(0, 80))
      load()
    } catch (e) { message.error('失败：' + e.message); load() }
  }

  async function onSetDefault(r) {
    await patch(`/providers/${r.id}`, { is_default: true })
    load()
  }

  async function onToggle(r) {
    await patch(`/providers/${r.id}`, { enabled: !r.enabled })
    load()
  }

  async function onDelete(r) {
    await del('/providers/' + r.id)
    load()
  }

  async function onCreateWO() {
    const v = await woForm.validateFields()
    await post('/work-orders', v)
    message.success('已创建')
    setWoOpen(false); woForm.resetFields(); load()
  }

  async function setWOStatus(id, status) {
    await patch(`/work-orders/${id}`, { status })
    load()
  }

  return (
    <Card title="服务商 / 智能体配置">
      <Tabs activeKey={tab} onChange={setTab} items={[
        {
          key: 'providers', label: 'AI 服务商',
          children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新增服务商</Button>
              </Space>
              <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 10 }}
                columns={[
                  { title: '名称', dataIndex: 'name' },
                  {
                    title: '类型', dataIndex: 'type', width: 130,
                    render: v => <Tag color="blue">{TYPE_PRESETS[v]?.label || v}</Tag>,
                  },
                  { title: '默认模型', dataIndex: 'model', render: v => v ? <code>{v}</code> : '-' },
                  { title: 'Endpoint', dataIndex: 'endpoint', render: v => <code style={{ fontSize: 12 }}>{v}</code> },
                  {
                    title: '默认', dataIndex: 'is_default', width: 80, render: v => v ? <Tag color="gold">默认</Tag> : '-',
                  },
                  {
                    title: '启用', dataIndex: 'enabled', width: 90, render: (v, r) => (
                      <Switch checked={v} onChange={() => onToggle(r)} />
                    ),
                  },
                  { title: '最近错误', dataIndex: 'last_error', render: v => v ? <Tag color="red">{v}</Tag> : '-' },
                  {
                    title: '操作', width: 220, render: (_, r) => (
                      <Space>
                        <Tooltip title="测试连通"><Button size="small" icon={<ApiOutlined />} onClick={() => onTest(r)} /></Tooltip>
                        {!r.is_default && <Tooltip title="设为默认"><Button size="small" icon={<StarOutlined />} onClick={() => onSetDefault(r)} /></Tooltip>}
                        <Button size="small" danger icon={<DeleteOutlined />} onClick={() => onDelete(r)} />
                      </Space>
                    ),
                  },
                ]} />
            </>
          ),
        },
        {
          key: 'work-orders', label: '维护工单',
          children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<ToolOutlined />} onClick={() => setWoOpen(true)}>新增工单</Button>
              </Space>
              <List
                dataSource={workOrders}
                renderItem={w => (
                  <List.Item actions={[
                    <Select key="st" size="small" value={w.status} style={{ width: 120 }}
                      onChange={(v) => setWOStatus(w.id, v)}
                      options={[
                        { value: 'pending', label: '待处理' },
                        { value: 'processing', label: '处理中' },
                        { value: 'done', label: '已完成' },
                        { value: 'failed', label: '失败' },
                      ]} />,
                    <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/work-orders/' + w.id); load() }} />,
                  ]}>
                    <List.Item.Meta
                      title={<Space>
                        <Tag color={w.status === 'done' ? 'green' : w.status === 'failed' ? 'red' : 'gold'}>{w.status}</Tag>
                        <span>{w.title}</span>
                      </Space>}
                      description={<>
                        <div>服务商 ID: {w.provider_id} {w.assignee && `· 受理人：${w.assignee}`} {w.contact && `· 联系方式：${w.contact}`}</div>
                        {w.note && <div style={{ color: '#8c8c8c', marginTop: 4 }}>{w.note}</div>}
                      </>}
                    />
                  </List.Item>
                )}
              />
            </>
          ),
        },
      ]} />

      <Modal title="新增服务商" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存" width={600}>
        <Form form={form} layout="vertical" initialValues={{ type: 'deepseek', enabled: true }}>
          <Form.Item name="name" label="名称（便于管理）" rules={[{ required: true }]}><Input placeholder="生产 DeepSeek" /></Form.Item>
          <Form.Item name="type" label="类型" rules={[{ required: true }]}>
            <Select options={Object.entries(TYPE_PRESETS).map(([k, v]) => ({ value: k, label: v.label }))}
              onChange={(v) => {
                const preset = TYPE_PRESETS[v]
                if (preset?.defaultEndpoint) form.setFieldsValue({ endpoint: preset.defaultEndpoint, model: preset.defaultModel })
              }} />
          </Form.Item>
          <Form.Item name="endpoint" label="Endpoint">
            <Input placeholder="留空将使用类型默认值" />
          </Form.Item>
          <Form.Item name="api_key" label="API Key" tooltip="Ollama 本地无需填"><Input.Password /></Form.Item>
          <Form.Item name="model" label="默认模型">
            <Input placeholder="如 deepseek-chat / gpt-4o-mini" />
          </Form.Item>
          <Form.Item name="is_default" label="设为默认服务商" valuePropName="checked"><Switch /></Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>

      <Modal title="新增维护工单" open={woOpen} onCancel={() => setWoOpen(false)} onOk={onCreateWO} okText="提交" width={520}>
        <Form form={woForm} layout="vertical">
          <Form.Item name="provider_id" label="关联服务商" rules={[{ required: true }]}>
            <Select options={data.map(p => ({ value: p.id, label: `${p.name} (${TYPE_PRESETS[p.type]?.label || p.type})` }))} />
          </Form.Item>
          <Form.Item name="title" label="标题" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="assignee" label="受理人"><Input /></Form.Item>
          <Form.Item name="contact" label="联系方式"><Input placeholder="电话 / 邮箱 / IM" /></Form.Item>
          <Form.Item name="note" label="说明"><Input.TextArea rows={3} /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}