import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Input, Modal, Form, Select, message } from 'antd'
import { PlusOutlined, DeleteOutlined, PlayCircleOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

export default function LogLibrary() {
  const [type, setType] = useState('')
  const [keyword, setKeyword] = useState('')
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [sources, setSources] = useState([])

  async function load() {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (type) qs.set('type', type)
      if (keyword) qs.set('keyword', keyword)
      const r = await get('/logs/queries?' + qs.toString())
      setData(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  async function loadSources() {
    const r = await get('/logs/sources')
    setSources(r || [])
  }
  useEffect(() => { load(); loadSources() }, [type])

  async function onCreate() {
    const v = await form.validateFields()
    await post('/logs/queries', v)
    message.success('已保存')
    setOpen(false); form.resetFields(); load()
  }

  return (
    <Card title="日志库（保存的查询）" extra={
      <Space>
        <Select value={type} onChange={setType} placeholder="类型" style={{ width: 140 }} allowClear
          options={[{ value: 'loki', label: 'Loki' }, { value: 'elasticsearch', label: 'Elasticsearch' }]} />
        <Input.Search placeholder="搜索名称/查询" value={keyword} onChange={e => setKeyword(e.target.value)} onSearch={load} style={{ width: 220 }} />
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建</Button>
      </Space>
    }>
      <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 15 }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '类型', dataIndex: 'source_type', render: v => <Tag color={v === 'loki' ? 'orange' : 'green'}>{v}</Tag> },
          { title: '时间范围', dataIndex: 'range', width: 110 },
          { title: '查询语句', dataIndex: 'query', render: v => <code style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-all' }}>{v}</code> },
          { title: '标签', dataIndex: 'tags' },
          { title: '更新时间', dataIndex: 'updated_at', width: 170, render: v => new Date(v).toLocaleString() },
          {
            title: '操作', width: 140, render: (_, r) => (
              <Space>
                <Button size="small" icon={<PlayCircleOutlined />} onClick={() => message.info('跳转对应查询页执行')}>运行</Button>
                <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/logs/queries/' + r.id); load() }} />
              </Space>
            ),
          },
        ]} />
      <Modal title="保存到日志库" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存">
        <Form form={form} layout="vertical" initialValues={{ range: '1h' }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="source_id" label="数据源" rules={[{ required: true }]}>
            <Select options={sources.map(s => ({ value: s.id, label: `${s.name} (${s.type})` }))} />
          </Form.Item>
          <Form.Item name="query" label="查询语句" rules={[{ required: true }]}><Input.TextArea rows={3} /></Form.Item>
          <Form.Item name="range" label="时间范围">
            <Select options={[{ value: '15m', label: '15m' }, { value: '1h', label: '1h' }, { value: '6h', label: '6h' }, { value: '24h', label: '24h' }, { value: '7d', label: '7d' }]} />
          </Form.Item>
          <Form.Item name="tags" label="标签"><Input placeholder="逗号分隔" /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}