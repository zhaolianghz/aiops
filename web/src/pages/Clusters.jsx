import React, { useEffect, useState } from 'react'
import { Table, Tag, Button, Modal, Form, Input, Select, message } from 'antd'
import { ReloadOutlined, PlusOutlined } from '@ant-design/icons'
import { get, post } from '../api'

export default function Clusters() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const load = async () => { setLoading(true); try { setRows(await get('/assets/clusters')) } finally { setLoading(false) } }
  useEffect(() => { load() }, [])

  const cols = [
    { title: '集群名', dataIndex: 'name' },
    { title: '来源', dataIndex: 'provider', render: v => <Tag>{v}</Tag> },
    { title: '区域', dataIndex: 'region' },
    { title: '版本', dataIndex: 'version' },
    { title: 'API Server', dataIndex: 'api_server' },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'running' ? 'green' : 'orange'}>{v || '-'}</Tag> },
  ]
  return <>
    <Button icon={<ReloadOutlined />} onClick={load} loading={loading} style={{ marginBottom: 16, marginRight: 8 }}>刷新</Button>
    <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>导入集群</Button>
    <Table rowKey="id" size="middle" loading={loading} dataSource={rows} columns={cols} />
    <Modal title="导入自建 K8s 集群" open={open} onCancel={() => setOpen(false)} onOk={async () => {
      try {
        await post('/assets/clusters', await form.validateFields())
        message.success('已导入')
        setOpen(false); form.resetFields(); load()
      } catch (e) { message.error(e.message) }
    }}>
      <Form form={form} layout="vertical">
        <Form.Item name="name" label="集群名" rules={[{ required: true }]}><Input /></Form.Item>
        <Form.Item name="api_server" label="API Server"><Input placeholder="https://..." /></Form.Item>
        <Form.Item name="kubeconfig" label="kubeconfig" rules={[{ required: true }]}><Input.TextArea rows={8} /></Form.Item>
      </Form>
    </Modal>
  </>
}
