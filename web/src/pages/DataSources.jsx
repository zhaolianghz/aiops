import React, { useEffect, useState } from 'react'
import { Card, Tabs, Table, Tag, Button, Space, Modal, Form, Input, Select, Switch, message } from 'antd'
import { PlusOutlined, DeleteOutlined, SyncOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

function SourceTable({ type, columns }) {
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()

  async function load() {
    setLoading(true)
    try {
      const r = await get(`/${type}`)
      setData(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [type])

  async function onCreate() {
    const v = await form.validateFields()
    await post(`/${type}`, v)
    message.success('已创建')
    setOpen(false); form.resetFields(); load()
  }

  return (
    <>
      <Space style={{ marginBottom: 12 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新增</Button>
      </Space>
      <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 15 }} columns={columns(load)} />
      <Modal title={`新增数据源（${type}）`} open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存" width={560}>
        <Form form={form} layout="vertical" initialValues={{ enabled: true }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="type" label="类型" rules={[{ required: true }]}>
            <Select options={[
              { value: 'loki', label: 'Loki' },
              { value: 'elasticsearch', label: 'Elasticsearch' },
              { value: 'zabbix', label: 'Zabbix' },
              { value: 'prometheus', label: 'Prometheus' },
            ]} />
          </Form.Item>
          <Form.Item name="endpoint" label="Endpoint" rules={[{ required: true }]}>
            <Input placeholder="http://loki.local:3100" />
          </Form.Item>
          <Form.Item name="username" label="用户名（可选）"><Input /></Form.Item>
          <Form.Item name="password" label="密码 / Token（可选）"><Input.Password /></Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
    </>
  )
}

export default function DataSources() {
  const logCols = (load) => [
    { title: '名称', dataIndex: 'name' },
    { title: '类型', dataIndex: 'type', render: v => <Tag color={v === 'loki' ? 'orange' : 'green'}>{v}</Tag> },
    { title: 'Endpoint', dataIndex: 'endpoint' },
    { title: '启用', dataIndex: 'enabled', render: v => v ? <Tag color="green">是</Tag> : <Tag>否</Tag> },
    { title: '错误', dataIndex: 'last_error', render: v => v ? <Tag color="red">{v}</Tag> : '-' },
    {
      title: '操作', width: 100, render: (_, r) => (
        <Button danger size="small" icon={<DeleteOutlined />} onClick={async () => { await del(`/logs/sources/${r.id}`); load() }} />
      ),
    },
  ]

  const monCols = (load) => [
    { title: '名称', dataIndex: 'name' },
    { title: '类型', dataIndex: 'type', render: v => <Tag color={v === 'zabbix' ? 'purple' : 'blue'}>{v}</Tag> },
    { title: 'Endpoint', dataIndex: 'endpoint' },
    { title: '启用', dataIndex: 'enabled', render: v => v ? <Tag color="green">是</Tag> : <Tag>否</Tag> },
    { title: '最近同步', dataIndex: 'last_sync', width: 170, render: v => v ? new Date(v).toLocaleString() : '-' },
    { title: '错误', dataIndex: 'last_error', render: v => v ? <Tag color="red">{v}</Tag> : '-' },
    {
      title: '操作', width: 160, render: (_, r) => (
        <Space>
          <Button size="small" icon={<SyncOutlined />} onClick={async () => { await post(`/monitoring/sources/${r.id}/sync`, {}); message.success('已触发'); load() }}>同步</Button>
          <Button danger size="small" icon={<DeleteOutlined />} onClick={async () => { await del(`/monitoring/sources/${r.id}`); load() }} />
        </Space>
      ),
    },
  ]

  return (
    <Card title="数据源">
      <Tabs items={[
        { key: 'log', label: '日志数据源（Loki / ES）', children: <SourceTable type="logs/sources" columns={logCols} /> },
        { key: 'mon', label: '监控数据源（Zabbix / Prometheus）', children: <SourceTable type="monitoring/sources" columns={monCols} /> },
      ]} />
    </Card>
  )
}