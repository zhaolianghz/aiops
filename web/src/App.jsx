import React from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { Layout, Menu } from 'antd'
import {
  CloudServerOutlined, DatabaseOutlined, ClusterOutlined,
  CloudUploadOutlined, DeploymentUnitOutlined, CodeOutlined,
} from '@ant-design/icons'
import { getToken } from './api'
import Login from './pages/Login'
import Servers from './pages/Servers'
import Databases from './pages/Databases'
import Clusters from './pages/Clusters'
import CloudAccounts from './pages/CloudAccounts'
import Pipelines from './pages/Pipelines'
import TerminalPage from './pages/TerminalPage'

const { Sider, Content, Header } = Layout

const items = [
  { key: 'servers', icon: <CloudServerOutlined />, label: '服务器' },
  { key: 'databases', icon: <DatabaseOutlined />, label: '数据库' },
  { key: 'clusters', icon: <ClusterOutlined />, label: 'Kubernetes' },
  { key: 'cloud', icon: <CloudUploadOutlined />, label: '云账号' },
  { key: 'cicd', icon: <DeploymentUnitOutlined />, label: 'CI/CD' },
]

function Shell({ children }) {
  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider theme="dark">
        <div style={{ color: '#fff', padding: 16, fontSize: 18, fontWeight: 600 }}>AIOps</div>
        <Menu theme="dark" mode="inline" defaultSelectedKeys={[location.pathname.split('/')[1] || 'servers']} items={items}
          onClick={({ key }) => (window.location.href = '/' + key)} />
      </Sider>
      <Layout>
        <Header style={{ background: '#fff', display: 'flex', justifyContent: 'flex-end', alignItems: 'center' }}>
          <a onClick={() => { localStorage.removeItem('token'); window.location.href = '/login' }}>退出登录</a>
        </Header>
        <Content style={{ padding: 24 }}>{children}</Content>
      </Layout>
    </Layout>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/" element={getToken() ? <Shell><Navigate to="/servers" /></Shell> : <Navigate to="/login" />}>
          <Route path="servers" element={<Shell><Servers /></Shell>} />
          <Route path="databases" element={<Shell><Databases /></Shell>} />
          <Route path="clusters" element={<Shell><Clusters /></Shell>} />
          <Route path="cloud" element={<Shell><CloudAccounts /></Shell>} />
          <Route path="cicd" element={<Shell><Pipelines /></Shell>} />
          <Route path="terminal/server/:id" element={<TerminalPage mode="server" />} />
          <Route path="terminal/exec/:cluster/:ns/:pod/:container" element={<TerminalPage mode="exec" />} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
