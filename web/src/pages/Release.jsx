import React, { useEffect, useState } from 'react'
import { Card, Tabs, Table, Tag, Button, Space, Modal, Form, Input, Select, InputNumber, Drawer, message } from 'antd'
import { PlusOutlined, RocketOutlined, RollbackOutlined, DeleteOutlined, AppstoreAddOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

const STATUS_COLORS = { pending: 'gold', running: 'blue', success: 'green', failed: 'red', rolledback: 'default' }
const STRATEGIES = ['rolling', 'bluegreen', 'canary']

export default function Release() {
  const [services, setServices] = useState([])
  const [deployments, setDeployments] = useState([])
  const [registries, setRegistries] = useState([])
  const [openSvc, setOpenSvc] = useState(false)
  const [openDep, setOpenDep] = useState(false)
  const [openReg, setOpenReg] = useState(false)
  const [depDetail, setDepDetail] = useState(null)
  const [svcForm] = Form.useForm()
  const [depForm] = Form.useForm()
  const [regForm] = Form.useForm()

  async function load() {
    try {
      const [ss, ds, rs] = await Promise.all([get('/release/services'), get('/release/deployments'), get('/release/registries')])
      setServices(ss || [])
      setDeployments(ds || [])
      setRegistries(rs || [])
    } catch (e) { message.error(e.message) }
  }
  useEffect(() => { load() }, [])

  async function onCreateSvc() {
    const v = await svcForm.validateFields()
    await post('/release/services', v)
    message.success('已创建服务')
    setOpenSvc(false); svcForm.resetFields(); load()
  }
  async function onCreateDep() {
    const v = await depForm.validateFields()
    await post('/release/deployments', v)
    message.success('已触发发布')
    setOpenDep(false); depForm.resetFields(); load()
    setTimeout(load, 2500)
  }
  async function onCreateReg() {
    const v = await regForm.validateFields()
    await post('/release/registries', v)
    message.success('已添加镜像仓库')
    setOpenReg(false); regForm.resetFields(); load()
  }

  async function rollback(r) {
    await post(`/release/deployments/${r.id}/rollback`, {})
    message.success('已触发回滚')
    load()
  }

  return (
    <Card title="应用发布">
      <Tabs items={[
        {
          key: 'services', label: '服务', children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<AppstoreAddOutlined />} onClick={() => setOpenSvc(true)}>新建服务</Button>
              </Space>
              <Table rowKey="id" dataSource={services} pagination={{ pageSize: 10 }}
                columns={[
                  { title: '名称', dataIndex: 'name' },
                  { title: '仓库', dataIndex: 'repo' },
                  { title: '镜像仓库', dataIndex: 'image_repo' },
                  { title: '集群', dataIndex: 'cluster' },
                  { title: '命名空间', dataIndex: 'namespace' },
                  { title: '副本数', dataIndex: 'replicas', width: 90 },
                  {
                    title: '操作', width: 100, render: (_, r) => (
                      <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/release/services/' + r.id); load() }} />
                    ),
                  },
                ]} />
              <Modal title="新建服务" open={openSvc} onCancel={() => setOpenSvc(false)} onOk={onCreateSvc} okText="保存">
                <Form form={svcForm} layout="vertical" initialValues={{ replicas: 1 }}>
                  <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
                  <Form.Item name="repo" label="代码仓库"><Input placeholder="git@..." /></Form.Item>
                  <Form.Item name="image_repo" label="镜像仓库"><Input placeholder="registry.example.com/app" /></Form.Item>
                  <Form.Item name="cluster" label="目标集群"><Input /></Form.Item>
                  <Form.Item name="namespace" label="命名空间"><Input placeholder="default" /></Form.Item>
                  <Form.Item name="replicas" label="副本数"><InputNumber min={1} /></Form.Item>
                </Form>
              </Modal>
            </>
          ),
        },
        {
          key: 'deployments', label: '发布单', children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<RocketOutlined />} onClick={() => setOpenDep(true)}>新建发布</Button>
              </Space>
              <Table rowKey="id" dataSource={deployments} pagination={{ pageSize: 10 }}
                onRow={(r) => ({ onClick: () => setDepDetail(r) })}
                columns={[
                  { title: 'ID', dataIndex: 'id', width: 70 },
                  { title: '服务', dataIndex: 'service' },
                  { title: '版本', dataIndex: 'version' },
                  { title: '策略', dataIndex: 'strategy', render: v => <Tag>{v}</Tag> },
                  { title: '状态', dataIndex: 'status', render: v => <Tag color={STATUS_COLORS[v]}>{v}</Tag> },
                  { title: '操作人', dataIndex: 'operator' },
                  { title: '创建时间', dataIndex: 'created_at', width: 170, render: v => new Date(v).toLocaleString() },
                  {
                    title: '操作', width: 100, render: (_, r) => (
                      <Button size="small" danger icon={<RollbackOutlined />} onClick={(e) => { e.stopPropagation(); rollback(r) }}>回滚</Button>
                    ),
                  },
                ]} />
              <Modal title="新建发布" open={openDep} onCancel={() => setOpenDep(false)} onOk={onCreateDep} okText="触发" width={520}>
                <Form form={depForm} layout="vertical" initialValues={{ strategy: 'rolling' }}>
                  <Form.Item name="service_id" label="服务" rules={[{ required: true }]}>
                    <Select options={services.map(s => ({ value: s.id, label: s.name }))} />
                  </Form.Item>
                  <Form.Item name="version" label="版本（镜像 tag）" rules={[{ required: true }]}><Input placeholder="v1.2.3" /></Form.Item>
                  <Form.Item name="strategy" label="发布策略">
                    <Select options={STRATEGIES.map(s => ({ value: s, label: s }))} />
                  </Form.Item>
                </Form>
              </Modal>
            </>
          ),
        },
        {
          key: 'registries', label: '镜像仓库', children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpenReg(true)}>添加镜像仓库</Button>
              </Space>
              <Table rowKey="id" dataSource={registries} pagination={{ pageSize: 10 }}
                columns={[
                  { title: '名称', dataIndex: 'name' },
                  { title: '类型', dataIndex: 'type', render: v => <Tag>{v}</Tag> },
                  { title: 'Endpoint', dataIndex: 'endpoint' },
                  { title: '用户名', dataIndex: 'username' },
                  { title: '启用', dataIndex: 'enabled', render: v => v ? <Tag color="green">是</Tag> : <Tag>否</Tag> },
                  {
                    title: '操作', width: 100, render: (_, r) => (
                      <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/release/registries/' + r.id); load() }} />
                    ),
                  },
                ]} />
              <Modal title="添加镜像仓库" open={openReg} onCancel={() => setOpenReg(false)} onOk={onCreateReg} okText="保存" width={520}>
                <Form form={regForm} layout="vertical" initialValues={{ type: 'harbor', enabled: true }}>
                  <Form.Item name="name" label="名称" rules={[{ required: true }]}><Input /></Form.Item>
                  <Form.Item name="type" label="类型">
                    <Select options={['harbor', 'acr', 'tcr', 'dockerhub'].map(v => ({ value: v, label: v }))} />
                  </Form.Item>
                  <Form.Item name="endpoint" label="Endpoint" rules={[{ required: true }]}><Input placeholder="https://harbor.example.com" /></Form.Item>
                  <Form.Item name="username" label="用户名"><Input /></Form.Item>
                  <Form.Item name="password" label="密码 / Token"><Input.Password /></Form.Item>
                </Form>
              </Modal>
            </>
          ),
        },
      ]} />
      <Drawer title={`发布 #${depDetail?.id} - ${depDetail?.service}`} open={!!depDetail} onClose={() => setDepDetail(null)} width={700}>
        {depDetail && (
          <>
            <p><b>版本：</b>{depDetail.version}　<b>策略：</b>{depDetail.strategy}</p>
            <p><b>状态：</b><Tag color={STATUS_COLORS[depDetail.status]}>{depDetail.status}</Tag></p>
            <p><b>操作人：</b>{depDetail.operator}　<b>创建：</b>{new Date(depDetail.created_at).toLocaleString()}</p>
            <p><b>结束：</b>{depDetail.ended_at ? new Date(depDetail.ended_at).toLocaleString() : '-'}</p>
            <h4>发布日志</h4>
            <pre style={{ background: '#1e1e1e', color: '#d4d4d4', padding: 12, borderRadius: 4, overflow: 'auto', maxHeight: 400 }}>
              {depDetail.log || '(等待日志...)'}
            </pre>
          </>
        )}
      </Drawer>
    </Card>
  )
}