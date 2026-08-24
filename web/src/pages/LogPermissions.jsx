import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Modal, Form, Select, Input, message } from 'antd'
import { PlusOutlined, DeleteOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

export default function LogPermissions() {
  const [data, setData] = useState([])
  const [sources, setSources] = useState([])
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  async function load() {
    try {
      const [ps, ss] = await Promise.all([get('/logs/permissions'), get('/logs/sources')])
      setData(ps || [])
      setSources(ss || [])
    } catch (e) { message.error(e.message) }
  }
  useEffect(() => { load() }, [])

  async function onCreate() {
    const v = await form.validateFields()
    await post('/logs/permissions', v)
    message.success('已授权')
    setOpen(false); form.resetFields(); load()
  }

  return (
    <Card title="日志权限" extra={
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新增授权</Button>
    }>
      <Table rowKey="id" dataSource={data} pagination={{ pageSize: 15 }}
        columns={[
          { title: '用户', dataIndex: 'username' },
          { title: '数据源', dataIndex: 'source_id', render: id => {
            const s = sources.find(x => x.id === id)
            return s ? <Tag color={s.type === 'loki' ? 'orange' : 'green'}>{s.name}</Tag> : '-'
          } },
          { title: '索引 / 标签', dataIndex: 'index', render: v => v ? <code>{v}</code> : <Tag>全部</Tag> },
          { title: '动作', dataIndex: 'action', width: 100, render: v => <Tag color={v === 'export' ? 'red' : v === 'query' ? 'gold' : 'blue'}>{v}</Tag> },
          { title: '授权时间', dataIndex: 'created_at', width: 170, render: v => new Date(v).toLocaleString() },
          {
            title: '操作', width: 100, render: (_, r) => (
              <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/logs/permissions/' + r.id); load() }} />
            ),
          },
        ]} />
      <Modal title="新增日志访问授权" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存">
        <Form form={form} layout="vertical" initialValues={{ action: 'view' }}>
          <Form.Item name="username" label="用户名" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="source_id" label="数据源" rules={[{ required: true }]}>
            <Select options={sources.map(s => ({ value: s.id, label: `${s.name} (${s.type})` }))} />
          </Form.Item>
          <Form.Item name="index" label="索引 / 标签（留空 = 全部）"><Input placeholder="如 logs-2026-* 或 {app=api}" /></Form.Item>
          <Form.Item name="action" label="动作">
            <Select options={[{ value: 'view', label: 'view' }, { value: 'query', label: 'query' }, { value: 'export', label: 'export' }]} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}