import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Modal, Form, Input, Select, Switch, message } from 'antd'
import { PlusOutlined, DeleteOutlined, MessageOutlined, ApiOutlined } from '@ant-design/icons'
import { get, post, patch, del } from '../api'

const TYPE_LABELS = {
  dingtalk: { label: '钉钉', color: 'blue' },
  wecom: { label: '企业微信', color: 'green' },
  feishu: { label: '飞书', color: 'purple' },
  webhook: { label: '通用 Webhook', color: 'orange' },
}

export default function NotifyChannels() {
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [testOpen, setTestOpen] = useState(false)
  const [testRow, setTestRow] = useState(null)

  async function load() {
    setLoading(true)
    try { setData((await get('/notify-channels')) || []) }
    catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  async function onCreate() {
    const v = await form.validateFields()
    await post('/notify-channels', v)
    message.success('已创建')
    setOpen(false); form.resetFields(); load()
  }

  async function onToggle(r) {
    await patch(`/notify-channels/${r.id}`, { enabled: !r.enabled })
    load()
  }

  async function onTest(r) {
    try {
      await post(`/notify-channels/${r.id}/test`, {})
      message.success('发送成功，去群里看看')
      load()
    } catch (e) {
      message.error('发送失败：' + e.message)
      load()
    }
  }

  async function onDelete(r) {
    await del(`/notify-channels/${r.id}`)
    load()
  }

  return (
    <Card title={<><MessageOutlined /> 通知渠道</>} extra={
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新增渠道</Button>
    }>
      <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 10 }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          {
            title: '类型', dataIndex: 'type', width: 130,
            render: v => <Tag color={TYPE_LABELS[v]?.color}>{TYPE_LABELS[v]?.label || v}</Tag>,
          },
          { title: 'Webhook', dataIndex: 'webhook', render: v => <code style={{ fontSize: 12 }}>{v}</code> },
          { title: '@mention', dataIndex: 'mention', render: v => v || '-' },
          { title: '启用', dataIndex: 'enabled', width: 100, render: (v, r) => (
            <Switch checked={v} onChange={() => onToggle(r)} />
          ) },
          { title: '最近错误', dataIndex: 'last_error', render: v => v ? <Tag color="red">{v}</Tag> : '-' },
          {
            title: '操作', width: 180, render: (_, r) => (
              <Space>
                <Button size="small" icon={<ApiOutlined />} onClick={() => onTest(r)}>测试</Button>
                <Button size="small" danger icon={<DeleteOutlined />} onClick={() => onDelete(r)} />
              </Space>
            ),
          },
        ]} />

      <Modal title="新增通知渠道" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存" width={580}>
        <Form form={form} layout="vertical" initialValues={{ type: 'dingtalk', enabled: true }}>
          <Form.Item name="name" label="名称（便于管理）" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="type" label="类型" rules={[{ required: true }]}>
            <Select onChange={() => {}} options={[
              { value: 'dingtalk', label: '钉钉群机器人' },
              { value: 'wecom', label: '企业微信群机器人' },
              { value: 'feishu', label: '飞书群机器人' },
              { value: 'webhook', label: '通用 Webhook（透传 JSON）' },
            ]} />
          </Form.Item>
          <Form.Item name="webhook" label="Webhook URL" rules={[{ required: true }]}>
            <Input placeholder="https://oapi.dingtalk.com/robot/send?access_token=..." />
          </Form.Item>
          <Form.Item name="secret" label="加签密钥（可选）" tooltip="钉钉/飞书需要时填，企业微信/Webhook 不需要">
            <Input.Password placeholder="SEC..." />
          </Form.Item>
          <Form.Item name="mention" label="@手机号 / 用户 ID（仅企业微信，多个逗号分隔）">
            <Input placeholder="@13800001111,userid" />
          </Form.Item>
          <Form.Item name="enabled" label="启用" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}