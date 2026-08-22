import React, { useEffect, useState } from 'react'
import { Table, Tag, Button, Modal, Form, Input, message, Drawer, Space, Tabs } from 'antd'
import { ReloadOutlined, PlusOutlined, SyncOutlined, CodeOutlined } from '@ant-design/icons'
import { get, post } from '../api'

function ClusterDetail({ cluster, onClose }) {
  const [pods, setPods] = useState([])
  const [deps, setDeps] = useState([])
  const [loading, setLoading] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const [p, d] = await Promise.all([
        get(`/assets/clusters/${cluster.name}/pods`),
        get(`/assets/clusters/${cluster.name}/workloads`),
      ])
      setPods(p || []); setDeps(d || [])
    } finally { setLoading(false) }
  }
  useEffect(() => { if (cluster) load() }, [cluster?.name])

  const openExec = (pod, container) => {
    window.open(`/terminal/exec/${cluster.name}/${pod.namespace}/${pod.name}/${container}`, '_blank')
  }

  const podCols = [
    { title: '命名空间', dataIndex: 'namespace' },
    { title: 'Pod', dataIndex: 'name' },
    { title: '状态', dataIndex: 'status', render: v => <Tag color={v === 'Running' ? 'green' : 'orange'}>{v}</Tag> },
    { title: '节点', dataIndex: 'node' },
    { title: 'Pod IP', dataIndex: 'pod_ip' },
    {
      title: '容器', dataIndex: 'containers', render: (v, pod) => {
        let list = []
        try { list = JSON.parse(v) } catch {}
        return <Space wrap>
          {list.map(c => (
            <Button key={c.name} size="small" icon={<CodeOutlined />}
              onClick={() => openExec(pod, c.name)}>{c.name}</Button>
          ))}
        </Space>
      }
    },
  ]
  const depCols = [
    { title: '命名空间', dataIndex: 'namespace' },
    { title: 'Deployment', dataIndex: 'name' },
    { title: '副本', render: (_, r) => `${r.ready}/${r.replicas}` },
    {
      title: '镜像', dataIndex: 'images', render: v => {
        let list = []
        try { list = JSON.parse(v) } catch {}
        return <span style={{ fontFamily: 'monospace', fontSize: 12 }}>{(list || []).join(', ')}</span>
      }
    },
  ]
  return (
    <Drawer title={`集群：${cluster?.name}`} open={!!cluster} onClose={onClose} width={900}>
      <Space style={{ marginBottom: 16 }}>
        <Button icon={<SyncOutlined />} loading={loading} onClick={async () => {
          try { await post(`/assets/clusters/${cluster.name}/sync`); message.success('同步完成'); load() }
          catch (e) { message.error(e.message) }
        }}>同步资源</Button>
        <Button icon={<ReloadOutlined />} onClick={load}>刷新</Button>
      </Space>
      <Tabs items={[
        { key: 'pods', label: `Pods (${pods.length})`, children: <Table rowKey="id" size="small" loading={loading} dataSource={pods} columns={podCols} pagination={{ pageSize: 20 }} /> },
        { key: 'deps', label: `Deployments (${deps.length})`, children: <Table rowKey="id" size="small" loading={loading} dataSource={deps} columns={depCols} pagination={{ pageSize: 20 }} /> },
      ]} />
    </Drawer>
  )
}

export default function Clusters() {
  const [rows, setRows] = useState([])
  const [loading, setLoading] = useState(false)
  const [open, setOpen] = useState(false)
  const [detail, setDetail] = useState(null)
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
    { title: '资源', render: (_, r) => <a onClick={() => setDetail(r)}>查看 Pod / 工作负载</a> },
  ]
  return <>
    <Button.Group style={{ marginBottom: 16 }}>
      <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>刷新</Button>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>导入集群</Button>
    </Button.Group>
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
    <ClusterDetail cluster={detail} onClose={() => setDetail(null)} />
  </>
}
