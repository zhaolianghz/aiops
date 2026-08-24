import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Modal, Form, Input, Select, InputNumber, message } from 'antd'
import { PlusOutlined, CheckOutlined, CloseOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

const STATUS_COLORS = { pending: 'gold', approved: 'green', rejected: 'red', done: 'blue' }
const TYPE_COLORS = { resource: 'blue', change: 'purple', access: 'cyan' }

export default function Tickets() {
  const [status, setStatus] = useState('')
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [detail, setDetail] = useState(null)

  async function load() {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (status) qs.set('status', status)
      const r = await get('/tickets?' + qs.toString())
      setData(r || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [status])

  async function openDetail(r) {
    const d = await get('/tickets/' + r.id)
    setDetail(d)
  }

  async function decide(id, decision) {
    await post(`/tickets/${id}/decide`, { decision, comment: '' })
    message.success('已' + (decision === 'approved' ? '批准' : '驳回'))
    setDetail(null)
    load()
  }

  async function onCreate() {
    const v = await form.validateFields()
    await post('/tickets', v)
    message.success('已提交工单')
    setOpen(false); form.resetFields(); load()
  }

  return (
    <Card title="资源申请 / 工单" extra={
      <Space>
        <Select value={status} onChange={setStatus} placeholder="状态" style={{ width: 140 }} allowClear
          options={[{ value: 'pending', label: '待审批' }, { value: 'approved', label: '已批准' }, { value: 'rejected', label: '已驳回' }, { value: 'done', label: '已完成' }]} />
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建工单</Button>
      </Space>
    }>
      <Table rowKey="id" loading={loading} dataSource={data} pagination={{ pageSize: 15 }}
        onRow={(r) => ({ onClick: () => openDetail(r) })}
        columns={[
          { title: '标题', dataIndex: 'title' },
          { title: '类型', dataIndex: 'type', render: v => <Tag color={TYPE_COLORS[v]}>{v}</Tag> },
          { title: '类别', dataIndex: 'category' },
          { title: '资源', dataIndex: 'resource' },
          { title: '数量', dataIndex: 'quantity', width: 80 },
          { title: '申请人', dataIndex: 'applicant' },
          { title: '审批人', dataIndex: 'approver' },
          { title: '状态', dataIndex: 'status', render: v => <Tag color={STATUS_COLORS[v]}>{v}</Tag> },
          { title: '创建时间', dataIndex: 'created_at', width: 170, render: v => new Date(v).toLocaleString() },
          { title: '操作', width: 100, render: (_, r) => <Button size="small" danger onClick={async (e) => { e.stopPropagation(); await del('/tickets/' + r.id); load() }}>删除</Button> },
        ]} />
      <Modal title="新建工单" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="提交" width={560}>
        <Form form={form} layout="vertical" initialValues={{ type: 'resource', quantity: 1 }}>
          <Form.Item name="title" label="标题" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="type" label="类型" rules={[{ required: true }]}>
            <Select options={[{ value: 'resource', label: '资源申请' }, { value: 'change', label: '变更' }, { value: 'access', label: '权限' }]} />
          </Form.Item>
          <Form.Item name="category" label="类别"><Input placeholder="server / db / k8s / network" /></Form.Item>
          <Form.Item name="resource" label="资源描述" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="quantity" label="数量"><InputNumber min={1} /></Form.Item>
          <Form.Item name="approver" label="审批人（用户名）"><Input placeholder="留空则 admin 默认" /></Form.Item>
          <Form.Item name="reason" label="申请原因"><Input.TextArea rows={3} /></Form.Item>
        </Form>
      </Modal>
      <Modal title={`工单 #${detail?.ticket?.id} - ${detail?.ticket?.title}`} open={!!detail} onCancel={() => setDetail(null)} footer={null} width={700}>
        {detail && (
          <>
            <p><b>类型：</b><Tag color={TYPE_COLORS[detail.ticket.type]}>{detail.ticket.type}</Tag>
              <b style={{ marginLeft: 16 }}>状态：</b><Tag color={STATUS_COLORS[detail.ticket.status]}>{detail.ticket.status}</Tag></p>
            <p><b>申请人：</b>{detail.ticket.applicant}（ID {detail.ticket.applicant_id}）</p>
            <p><b>资源：</b>{detail.ticket.resource} × {detail.ticket.quantity}</p>
            <p><b>原因：</b>{detail.ticket.reason || '-'}</p>
            <h4>审批记录</h4>
            {detail.approvals?.length ? detail.approvals.map(ap => (
              <p key={ap.id}>Step {ap.step} - {ap.approver || '(待定)'}：
                <Tag color={STATUS_COLORS[ap.decision === 'pending' ? 'pending' : ap.decision]}>{ap.decision}</Tag>
                {ap.comment && <span style={{ marginLeft: 8 }}>{ap.comment}</span>}
              </p>
            )) : <p>无审批记录</p>}
            {detail.ticket.status === 'pending' && (
              <Space>
                <Button type="primary" icon={<CheckOutlined />} onClick={() => decide(detail.ticket.id, 'approved')}>批准</Button>
                <Button danger icon={<CloseOutlined />} onClick={() => decide(detail.ticket.id, 'rejected')}>驳回</Button>
              </Space>
            )}
          </>
        )}
      </Modal>
    </Card>
  )
}