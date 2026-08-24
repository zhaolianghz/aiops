import React, { useEffect, useState } from 'react'
import { Card, Table, Tag, Button, Space, Modal, Form, Input, InputNumber, Select, Switch, message, Drawer, Typography } from 'antd'
import { PlusOutlined, PlayCircleOutlined, DeleteOutlined } from '@ant-design/icons'
import { get, post, del, patch } from '../api'

const { Text, Paragraph } = Typography
const STATUS_COLORS = { success: 'green', failed: 'red', running: 'blue', pending: 'gold' }

export default function Jobs() {
  const [tasks, setTasks] = useState([])
  const [runs, setRuns] = useState([])
  const [open, setOpen] = useState(false)
  const [form] = Form.useForm()
  const [runDetail, setRunDetail] = useState(null)
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const [ts, rs] = await Promise.all([get('/jobs/tasks'), get('/jobs/runs')])
      setTasks(ts || [])
      setRuns(rs || [])
    } catch (e) { message.error(e.message) }
    finally { setLoading(false) }
  }
  useEffect(() => { load() }, [])

  async function onCreate() {
    const v = await form.validateFields()
    if (typeof v.targets === 'string') {
      try { v.targets = JSON.parse(v.targets) } catch { v.targets = [] }
    }
    await post('/jobs/tasks', v)
    message.success('已创建')
    setOpen(false); form.resetFields(); load()
  }

  async function run(t) {
    await post(`/jobs/tasks/${t.id}/run`, {})
    message.success('已触发执行')
    setTimeout(load, 1500)
  }

  async function toggle(t) {
    await patch(`/jobs/tasks/${t.id}`, { status: t.status === 'enabled' ? 'disabled' : 'enabled' })
    load()
  }

  return (
    <Card title="作业任务" extra={
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建任务</Button>
    }>
      <Table rowKey="id" loading={loading} dataSource={tasks} pagination={{ pageSize: 10 }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '类型', dataIndex: 'type', render: v => <Tag>{v}</Tag> },
          { title: '命令', dataIndex: 'command', render: v => <code style={{ whiteSpace: 'pre-wrap' }}>{v?.slice(0, 80)}</code> },
          { title: 'Cron', dataIndex: 'cron_expr', render: v => v ? <code>{v}</code> : '-' },
          { title: '超时(s)', dataIndex: 'timeout_sec', width: 90 },
          { title: '启用', dataIndex: 'status', width: 100, render: (v, r) => <Switch checked={v === 'enabled'} onChange={() => toggle(r)} /> },
          { title: '最近执行', dataIndex: 'last_run_id', width: 110, render: v => v ? `#${v}` : '-' },
          {
            title: '操作', width: 220, render: (_, r) => (
              <Space>
                <Button size="small" type="primary" icon={<PlayCircleOutlined />} onClick={() => run(r)}>执行</Button>
                <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/jobs/tasks/' + r.id); load() }} />
              </Space>
            ),
          },
        ]} />

      <h3 style={{ marginTop: 24 }}>执行历史</h3>
      <Table rowKey="id" dataSource={runs} pagination={{ pageSize: 10 }} size="small"
        onRow={(r) => ({ onClick: () => setRunDetail(r) })}
        columns={[
          { title: 'ID', dataIndex: 'id', width: 70 },
          { title: '任务', dataIndex: 'task_id', width: 90, render: v => `#${v}` },
          { title: '状态', dataIndex: 'status', render: v => <Tag color={STATUS_COLORS[v]}>{v}</Tag> },
          { title: '触发', dataIndex: 'trigger_by' },
          { title: '开始', dataIndex: 'started_at', width: 170, render: v => new Date(v).toLocaleString() },
          { title: '结束', dataIndex: 'ended_at', width: 170, render: v => v ? new Date(v).toLocaleString() : '-' },
          { title: '错误', dataIndex: 'error', render: v => v ? <Tag color="red">{v}</Tag> : '-' },
        ]} />

      <Drawer title={`执行 #${runDetail?.id}`} open={!!runDetail} onClose={() => setRunDetail(null)} width={700}>
        {runDetail && (
          <>
            <p><b>任务：</b>#{runDetail.task_id}</p>
            <p><b>状态：</b><Tag color={STATUS_COLORS[runDetail.status]}>{runDetail.status}</Tag></p>
            <p><b>触发：</b>{runDetail.trigger_by}</p>
            <p><b>开始：</b>{new Date(runDetail.started_at).toLocaleString()}</p>
            <p><b>结束：</b>{runDetail.ended_at ? new Date(runDetail.ended_at).toLocaleString() : '-'}</p>
            <h4>输出</h4>
            <pre style={{ background: '#1e1e1e', color: '#d4d4d4', padding: 12, borderRadius: 4, overflow: 'auto', maxHeight: 400 }}>
              {runDetail.output || '(无)'}
            </pre>
            {runDetail.error && (
              <>
                <h4>错误</h4>
                <pre style={{ background: '#2a1a1a', color: '#ff6b6b', padding: 12, borderRadius: 4 }}>
                  {runDetail.error}
                </pre>
              </>
            )}
          </>
        )}
      </Drawer>

      <Modal title="新建作业任务" open={open} onCancel={() => setOpen(false)} onOk={onCreate} okText="保存" width={560}>
        <Form form={form} layout="vertical" initialValues={{ type: 'script', timeout_sec: 60, status: 'enabled' }}>
          <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="type" label="类型">
            <Select options={[{ value: 'script' }, { value: 'ansible' }, { value: 'cron' }].map(o => ({ ...o, label: o.value }))} />
          </Form.Item>
          <Form.Item name="command" label="命令 / 脚本" rules={[{ required: true }]}><Input.TextArea rows={4} /></Form.Item>
          <Form.Item name="cron_expr" label="Cron 表达式（可选）"><Input placeholder="* */5 * * *" /></Form.Item>
          <Form.Item name="timeout_sec" label="超时（秒）"><InputNumber min={1} /></Form.Item>
          <Form.Item name="targets" label="目标主机（JSON）">
            <Input placeholder='[{"host_id":1},{"host_id":2}]' />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  )
}