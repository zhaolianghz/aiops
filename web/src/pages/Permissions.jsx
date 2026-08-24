import React, { useEffect, useState } from 'react'
import { Card, Tabs, Table, Tag, Button, Space, Modal, Form, Input, Select, message, Drawer, Checkbox } from 'antd'
import { PlusOutlined, DeleteOutlined, KeyOutlined } from '@ant-design/icons'
import { get, post, del } from '../api'

const SUBJECTS = ['server', 'db', 'cluster', 'pipeline', 'cloud']
const ACTIONS = ['view', 'edit', 'exec', 'deploy']

export default function Permissions() {
  const [users, setUsers] = useState([])
  const [roles, setRoles] = useState([])
  const [openRole, setOpenRole] = useState(false)
  const [form] = Form.useForm()
  const [permDrawer, setPermDrawer] = useState(null)
  const [userRoles, setUserRoles] = useState({})

  async function load() {
    try {
      const [us, rs] = await Promise.all([get('/admin/users'), get('/admin/roles')])
      setUsers(us || [])
      setRoles(rs || [])
      const ur = {}
      ;(us || []).forEach(u => { ur[u.id] = (u.roles || []).map(r => r.id) })
      setUserRoles(ur)
    } catch (e) { message.error(e.message) }
  }
  useEffect(() => { load() }, [])

  async function onCreateRole() {
    const v = await form.validateFields()
    await post('/admin/roles', v)
    message.success('已创建角色')
    setOpenRole(false); form.resetFields(); load()
  }

  async function savePerms(roleId, perms) {
    await post(`/admin/roles/${roleId}/perms`, { perms })
    message.success('权限已更新')
    load()
  }

  async function toggleUserRole(uid, roleId, checked) {
    const cur = new Set(userRoles[uid] || [])
    if (checked) cur.add(roleId); else cur.delete(roleId)
    const next = Array.from(cur)
    setUserRoles({ ...userRoles, [uid]: next })
    await post(`/admin/users/${uid}/roles`, { role_ids: next })
    message.success('已更新')
  }

  return (
    <Card title={<><KeyOutlined /> 权限管理</>}>
      <Tabs items={[
        {
          key: 'users', label: '用户', children: (
            <Table rowKey="id" dataSource={users} pagination={{ pageSize: 15 }}
              columns={[
                { title: '用户名', dataIndex: 'username' },
                { title: '邮箱', dataIndex: 'email' },
                { title: '来源', dataIndex: 'source', render: v => <Tag>{v}</Tag> },
                { title: '管理员', dataIndex: 'is_admin', width: 100, render: v => v ? <Tag color="red">是</Tag> : <Tag>否</Tag> },
                { title: '状态', dataIndex: 'disabled', width: 100, render: v => v ? <Tag color="default">禁用</Tag> : <Tag color="green">正常</Tag> },
                {
                  title: '角色', render: (_, r) => (
                    <Space wrap>
                      {roles.map(ro => (
                        <Checkbox key={ro.id}
                          checked={(userRoles[r.id] || []).includes(ro.id)}
                          onChange={e => toggleUserRole(r.id, ro.id, e.target.checked)}>
                          {ro.name}
                        </Checkbox>
                      ))}
                    </Space>
                  ),
                },
              ]} />
          ),
        },
        {
          key: 'roles', label: '角色', children: (
            <>
              <Space style={{ marginBottom: 12 }}>
                <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpenRole(true)}>新建角色</Button>
              </Space>
              <Table rowKey="id" dataSource={roles} pagination={{ pageSize: 15 }}
                columns={[
                  { title: '名称', dataIndex: 'name' },
                  { title: '描述', dataIndex: 'description' },
                  { title: '权限数', render: (_, r) => (r.permissions || []).length },
                  {
                    title: '操作', width: 160, render: (_, r) => (
                      <Space>
                        <Button size="small" onClick={() => setPermDrawer(r)}>编辑权限</Button>
                        <Button size="small" danger icon={<DeleteOutlined />} onClick={async () => { await del('/admin/roles/' + r.id); load() }} />
                      </Space>
                    ),
                  },
                ]} />
            </>
          ),
        },
      ]} />
      <Modal title="新建角色" open={openRole} onCancel={() => setOpenRole(false)} onOk={onCreateRole} okText="保存">
        <Form form={form} layout="vertical">
          <Form.Item name="name" label="角色名" rules={[{ required: true }]}><Input /></Form.Item>
          <Form.Item name="description" label="描述"><Input.TextArea rows={2} /></Form.Item>
        </Form>
      </Modal>
      <PermDrawer
        role={permDrawer}
        onClose={() => setPermDrawer(null)}
        onSave={(perms) => { savePerms(permDrawer.id, perms); setPermDrawer(null) }}
      />
    </Card>
  )
}

function PermDrawer({ role, onClose, onSave }) {
  const [matrix, setMatrix] = useState({})
  useEffect(() => {
    if (!role) return
    const m = {}
    ;(role.permissions || []).forEach(p => { m[`${p.subject}:${p.action}`] = true })
    setMatrix(m)
  }, [role])
  if (!role) return null
  const toggle = (key) => setMatrix({ ...matrix, [key]: !matrix[key] })
  return (
    <Drawer title={`编辑权限 · ${role.name}`} open={!!role} onClose={onClose} width={560}>
      <table style={{ width: '100%', borderCollapse: 'collapse' }}>
        <thead>
          <tr>
            <th style={{ padding: 8, textAlign: 'left' }}>资源 / 动作</th>
            {ACTIONS.map(a => <th key={a} style={{ padding: 8 }}>{a}</th>)}
          </tr>
        </thead>
        <tbody>
          {SUBJECTS.map(s => (
            <tr key={s}>
              <td style={{ padding: 8 }}><b>{s}</b></td>
              {ACTIONS.map(a => {
                const k = `${s}:${a}`
                return (
                  <td key={k} style={{ padding: 8, textAlign: 'center' }}>
                    <Checkbox checked={!!matrix[k]} onChange={() => toggle(k)} />
                  </td>
                )
              })}
            </tr>
          ))}
        </tbody>
      </table>
      <Button type="primary" style={{ marginTop: 16 }}
        onClick={() => {
          const perms = []
          Object.keys(matrix).filter(k => matrix[k]).forEach(k => {
            const [subject, action] = k.split(':')
            perms.push({ subject, action, scope: '*' })
          })
          onSave(perms)
        }}>保存</Button>
    </Drawer>
  )
}