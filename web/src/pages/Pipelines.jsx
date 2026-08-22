import React, { useEffect, useState } from 'react'
import { Table, Tag, Button, Modal, Form, Input, Select, message, Space, Drawer, Timeline } from 'antd'
import { ReloadOutlined, PlusOutlined, CaretRightOutlined } from '@ant-design/icons'
import { get, post, del, getToken } from '../api'

const SAMPLE_STAGES = JSON.stringify([
  { name: 'build', commands: ['echo building', 'docker build -t app:latest .'] },
  { name: 'deploy', commands: ['kubectl set image deploy/app app=app:latest'] },
], null, 2)

export default function Pipelines() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [detail, setDetail] = useState(null)
  const [log, setLog] = useState('')
  const [form] = Form.useForm()
  const load = async () => { setLoading(true); try { setRows(await get('/cicd/pipelines')) } finally { setLoading(false) } }
  useEffect(() => { load() }, [])

  const run = async (id) => {
    const res = await post(`/cicd/pipelines/${id}/run`)
    if (res.external) { message.info('外部 CI，跳转：' + res.url); window.open(res.url, '_blank'); return }
    message.success('已触发运行 #' + res.id)
    setTimeout(() => showRun(res.id), 1000)
  }
  const showRun = async (id) => {
    const r = await get('/cicd/runs/' + id)
    setDetail(r); setLog(await (await fetch(`/api/v1/cicd/runs/${id}/log`, { headers: { Authorization: 'Bearer ' + getToken() } })).text())
  }
  const copyWebhook = async (id) => {
    try {
      const r = await get(`/cicd/pipelines/${id}/webhook`)
      await navigator.clipboard.writeText(location.origin + r.url)
      message.success('Webhook URL 已复制')
    } catch (e) { message.error(e.message) }
  }

  const cols = [
    { title: '名称', dataIndex: 'name' },
    { title: '项目', dataIndex: 'project' },
    { title: '分支', dataIndex: 'branch', render: v => <Tag>{v || '-'}</Tag> },
    { title: '外部 CI', dataIndex: 'external_ci', render: v => v ? <Tag color="blue">{v}</Tag> : <Tag>自研</Tag> },
    { title: '部署目标', dataIndex: 'deploy_to' },
    {
      title: '操作', render: (_, r) => (
        <Space>
          <Button size="small" type="primary" icon={<CaretRightOutlined />} onClick={() => run(r.id)}>运行</Button>
          <Button size="small" onClick={async () => { const d = await get('/cicd/pipelines/' + r.id); setDetail(d) }}>详情</Button>
          <Button size="small" onClick={() => copyWebhook(r.id)}>Webhook</Button>
          <Button size="small" danger onClick={async () => { await del('/cicd/pipelines/' + r.id); load() }} />
        </Space>
      )
    },
  ]
  return <>
    <Space style={{ marginBottom: 16 }}>
      <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>刷新</Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>新建流水线</Button>
    </Space>
    <Table rowKey="id" size="middle" loading={loading} dataSource={rows} columns={cols} />

    <Modal title="新建流水线" open={open} onCancel={() => setOpen(false)} width={640} onOk={async () => {
      try {
        const v = await form.validateFields()
        await post('/cicd/pipelines', v)
        message.success('已创建'); setOpen(false); form.resetFields(); load()
      } catch (e) { message.error(e.message) }
    }}>
      <Form form={form} layout="vertical" initialValues={{ branch: 'main', stages: SAMPLE_STAGES }}>
        <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
        <Form.Item name="project" label="项目"><Input /></Form.Item>
        <Form.Item name="repo_url" label="仓库地址"><Input placeholder="https://git..." /></Form.Item>
        <Form.Item name="branch" label="分支"><Input /></Form.Item>
        <Form.Item name="deploy_to" label="部署目标">
          <Select allowClear options={[{ value: 'k8s', label: 'Kubernetes' }, { value: 'host', label: '主机' }, { value: 'none', label: '仅构建' }]} />
        </Form.Item>
        <Form.Item name="external_ci" label="外部 CI（可选）">
          <Select allowClear options={[{ value: 'gitlab', label: 'GitLab CI' }, { value: 'jenkins', label: 'Jenkins' }, { value: 'argocd', label: 'ArgoCD' }]} />
        </Form.Item>
        <Form.Item name="stages" label="阶段定义（JSON，自研引擎执行）">
          <Input.TextArea rows={8} style={{ fontFamily: 'monospace' }} />
        </Form.Item>
      </Form>
    </Modal>

    <Drawer title={detail?.pipeline?.name + ' · 运行历史'} open={!!detail} onClose={() => setDetail(null)} width={720}>
      <Timeline items={(detail?.runs || []).map(r => ({
        color: r.status === 'success' ? 'green' : r.status === 'failed' ? 'red' : 'blue',
        children: <a onClick={() => showRun(r.id)}>#{r.id} {r.status} {r.started_at && new Date(r.started_at).toLocaleString()}</a>,
      }))} />
      {log && <>
        <h4>日志</h4>
        <pre style={{ background: '#1e1e1e', color: '#ddd', padding: 12, borderRadius: 4, maxHeight: 480, overflow: 'auto', fontSize: 12 }}>{log}</pre>
      </>}
    </Drawer>
  </>
}
