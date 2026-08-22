import React, { useEffect, useState } from 'react'
import { Table, Tag, Button, Modal, Form, Input, Select, Switch, message, Space } from 'antd'
import { ReloadOutlined, PlusOutlined, SyncOutlined, DeleteOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

export default function CloudAccounts() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const load = async () => { setLoading(true); try { setRows(await get('/cloud/accounts')) } finally { setLoading(false) } }
  useEffect(() => { load() }, [])

  const sync = async (id) => {
    try { await post(`/cloud/accounts/${id}/sync`); message.success('同步完成'); load() }
    catch (e) { message.error(e.message) }
  }

  const cols = [
    { title: '名称', dataIndex: 'name' },
    { title: '云厂商', dataIndex: 'provider', render: v => <Tag color="blue">{v}</Tag> },
    { title: '区域', dataIndex: 'region' },
    { title: '启用', dataIndex: 'enabled', render: v => <Tag color={v ? 'green' : 'default'}>{v ? '是' : '否'}</Tag> },
    { title: '最近同步', dataIndex: 'last_sync', render: v => v ? new Date(v).toLocaleString() : '-' },
    { title: '同步错误', dataIndex: 'last_error', ellipsis: true },
    {
      title: '操作', render: (_, r) => (
        <Space>
          <Button size="small" icon={<SyncOutlined />} onClick={() => sync(r.id)}>同步</Button>
          <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/cloud/accounts/' + r.id); load() }} />
        </Space>
      )
    },
  ]
  return <>
    <Space style={{ marginBottom: 16 }}>
      <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>刷新</Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>添加云账号</Button>
    </Space>
    <Table rowKey="id" size="middle" loading={loading} dataSource={rows} columns={cols} />
    <Modal title="添加云账号" open={open} onCancel={() => setOpen(false)} onOk={async () => {
      try {
        const v = await form.validateFields()
        // azure 的 tenant/subscription 收进 extra JSON
        if (v.provider === 'azure') {
          v.extra = JSON.stringify({ tenant_id: v.tenant_id, subscription_id: v.subscription_id })
          delete v.tenant_id; delete v.subscription_id
        }
        await post('/cloud/accounts', v)
        message.success('已创建，正在后台同步')
        setOpen(false); form.resetFields(); load()
      } catch (e) { message.error(e.message) }
    }}>
      <Form form={form} layout="vertical" initialValues={{ enabled: true, region: 'cn-hangzhou' }}>
        <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
        <Form.Item name="provider" label="云厂商" rules={[{ required: true }]}>
          <Select options={[
            { value: 'aliyun', label: '阿里云' },
            { value: 'tencent', label: '腾讯云' },
            { value: 'aws', label: 'AWS' },
            { value: 'azure', label: 'Azure' },
            { value: 'gcp', label: 'Google Cloud' },
          ]} />
        </Form.Item>
        <Form.Item noStyle shouldUpdate={(p, c) => p.provider !== c.provider}>
          {({ getFieldValue }) => {
            const pv = Form.useWatch('provider', form)
            if (pv === 'gcp') {
              return <>
                <Form.Item name="region" label="区域" initialValue="global"><Input /></Form.Item>
                <Form.Item name="access_key" label="服务账号 client_email" rules={[{ required: true }]}><Input /></Form.Item>
                <Form.Item name="secret" label="服务账号 JSON（完整内容）" rules={[{ required: true }]}><Input.TextArea rows={6} style={{ fontFamily: 'monospace' }} /></Form.Item>
              </>
            }
            if (pv === 'azure') {
              return <>
                <Form.Item name="region" label="区域" rules={[{ required: true }]}><Input placeholder="eastasia / eastus" /></Form.Item>
                <Form.Item name="access_key" label="Client ID (appId)" rules={[{ required: true }]}><Input /></Form.Item>
                <Form.Item name="secret" label="Client Secret" rules={[{ required: true }]}><Input.Password /></Form.Item>
                <Form.Item name="tenant_id" label="Tenant ID" rules={[{ required: true }]}><Input /></Form.Item>
                <Form.Item name="subscription_id" label="Subscription ID" rules={[{ required: true }]}><Input /></Form.Item>
              </>
            }
            return <>
              <Form.Item name="region" label="区域" rules={[{ required: true }]}><Input /></Form.Item>
              <Form.Item name="access_key" label="Access Key ID" rules={[{ required: true }]}><Input /></Form.Item>
              <Form.Item name="secret" label="Access Key Secret" rules={[{ required: true }]}><Input.Password /></Form.Item>
            </>
          }}
        </Form.Item>
        <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
      </Form>
    </Modal>
  </>
}
