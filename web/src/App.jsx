import React, { useState } from 'react'
import { BrowserRouter, Routes, Route, Navigate, useNavigate, useLocation } from 'react-router-dom'
import { Layout, Menu, Button, Dropdown, Avatar, Space, Tooltip } from 'antd'
import {
  DashboardOutlined, DatabaseOutlined, ClusterOutlined,
  CloudUploadOutlined, RocketOutlined, MonitorOutlined,
  FileTextOutlined, ToolOutlined, RobotOutlined, FileDoneOutlined,
  AppstoreOutlined, LogoutOutlined, GlobalOutlined, BellOutlined,
  MenuFoldOutlined, MenuUnfoldOutlined, KeyOutlined, MessageOutlined,
} from '@ant-design/icons'
import { getToken, clearToken } from './api'
import Login from './pages/Login'
import Servers from './pages/Servers'
import Databases from './pages/Databases'
import Clusters from './pages/Clusters'
import CloudAccounts from './pages/CloudAccounts'
import Pipelines from './pages/Pipelines'
import TerminalPage from './pages/TerminalPage'
import MonitorOverview from './pages/MonitorOverview'
import MonitorHosts from './pages/MonitorHosts'
import MonitorTraces from './pages/MonitorTraces'
import MonitorAlerts from './pages/MonitorAlerts'
import LogsView from './pages/LogsView'
import LogLibrary from './pages/LogLibrary'
import LogAlerts from './pages/LogAlerts'
import LogPermissions from './pages/LogPermissions'
import DataSources from './pages/DataSources'
import AIOps from './pages/AIOps'
import Tickets from './pages/Tickets'
import Jobs from './pages/Jobs'
import Release from './pages/Release'
import Assets from './pages/Assets'
import Dashboard from './pages/Dashboard'
import MonitorDetail from './pages/MonitorDetail'
import K8s from './pages/K8s'
import Permissions from './pages/Permissions'
import NotifyChannels from './pages/NotifyChannels'
import Providers from './pages/Providers'
import ChatBuddy from './pages/ChatBuddy'
import Placeholder from './pages/Placeholder'

const { Sider, Content, Header } = Layout

const items = [
  { key: '/dashboard', icon: <DashboardOutlined />, label: '仪表盘' },
  { key: '/assets', icon: <DatabaseOutlined />, label: '资产管理' },
  { key: '/clusters', icon: <ClusterOutlined />, label: 'Kubernetes' },
  { key: '/release', icon: <RocketOutlined />, label: '应用发布' },
  {
    key: '/monitoring', icon: <MonitorOutlined />, label: '监控中心',
    children: [
      { key: '/monitoring/overview', label: '监控大屏' },
      { key: '/monitoring/hosts', label: '资源监控' },
      { key: '/monitoring/traces', label: '链路追踪' },
      { key: '/monitoring/alerts', label: '告警中心' },
    ],
  },
  { key: '/datasources', icon: <CloudUploadOutlined />, label: '数据源' },
  {
    key: '/logs', icon: <FileTextOutlined />, label: '日志中心',
    children: [
      { key: '/logs/loki', label: 'Loki 查询' },
      { key: '/logs/es', label: 'ES 查询' },
      { key: '/logs/library', label: '日志库' },
      { key: '/logs/alerts', label: '日志告警' },
      { key: '/logs/permissions', label: '日志权限' },
    ],
  },
  { key: '/jobs', icon: <ToolOutlined />, label: '作业任务' },
  { key: '/aiops', icon: <RobotOutlined />, label: 'AIOps 智能' },
  { key: '/request', icon: <FileDoneOutlined />, label: '资源申请' },
  { key: '/chat', icon: <MessageOutlined />, label: '智能问答' },
]

function Shell({ children }) {
  const nav = useNavigate()
  const loc = useLocation()
  const [collapsed, setCollapsed] = useState(false)

  const userMenu = [
    { key: 'perm', icon: <KeyOutlined />, label: '权限管理', onClick: () => nav('/permissions') },
    { key: 'notify', icon: <MessageOutlined />, label: '通知渠道', onClick: () => nav('/notify-channels') },
    { key: 'prov', icon: <RobotOutlined />, label: '服务商配置', onClick: () => nav('/providers') },
    { type: 'divider' },
    { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: () => { clearToken(); nav('/login') } },
  ]

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider theme="dark" collapsible collapsed={collapsed} trigger={null} width={220}>
        <div style={{ color: '#fff', padding: '16px', fontSize: 18, fontWeight: 600, display: 'flex', alignItems: 'center', gap: 8 }}>
          <AppstoreOutlined style={{ color: '#1677ff' }} /> {!collapsed && 'AIOps平台'}
        </div>
        <Menu
          theme="dark" mode="inline"
          selectedKeys={[loc.pathname]}
          defaultOpenKeys={items.filter(i => i.children && loc.pathname.startsWith(i.key)).map(i => i.key)}
          items={items}
          onClick={({ key }) => nav(key)}
        />
        <div style={{ position: 'absolute', bottom: 12, left: 16, right: 16, color: '#8c8c8c', fontSize: 12 }}>
          {!collapsed && 'AIOps v1.0.0'}
        </div>
      </Sider>
      <Layout>
        <Header style={{ background: '#fff', padding: '0 16px', display: 'flex', justifyContent: 'space-between', alignItems: 'center', borderBottom: '1px solid #f0f0f0' }}>
          <Space>
            <Button type="text" icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />} onClick={() => setCollapsed(!collapsed)} />
          </Space>
          <Space size="middle">
            <Tooltip title="语言"><GlobalOutlined style={{ fontSize: 16 }} /></Tooltip>
            <Tooltip title="文字大小"><span style={{ fontSize: 14 }}>文A</span></Tooltip>
            <Tooltip title="通知"><BellOutlined style={{ fontSize: 16 }} /></Tooltip>
            <Dropdown menu={{ items: userMenu }}>
              <Space style={{ cursor: 'pointer' }}>
                <Avatar style={{ background: '#1677ff' }}>管</Avatar>
                <span>管理员</span>
              </Space>
            </Dropdown>
          </Space>
        </Header>
        <Content style={{ padding: 16, background: '#f5f5f5' }}>{children}</Content>
      </Layout>
    </Layout>
  )
}

const Guard = ({ children }) => getToken() ? children : <Navigate to="/login" replace />

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/terminal/server/:id" element={<Guard><TerminalPage mode="server" /></Guard>} />
        <Route path="/terminal/exec/:cluster/:ns/:pod/:container" element={<Guard><TerminalPage mode="exec" /></Guard>} />

        <Route path="/servers" element={<Guard><Shell><Servers /></Shell></Guard>} />
        <Route path="/databases" element={<Guard><Shell><Databases /></Shell></Guard>} />
        <Route path="/dashboard" element={<Guard><Shell><Dashboard /></Shell></Guard>} />
        <Route path="/assets" element={<Guard><Shell><Assets /></Shell></Guard>} />
        <Route path="/clusters" element={<Guard><Shell><Clusters /></Shell></Guard>} />
        <Route path="/cloud" element={<Guard><Shell><CloudAccounts /></Shell></Guard>} />
        <Route path="/cicd" element={<Guard><Shell><Pipelines /></Shell></Guard>} />

        <Route path="/monitoring/overview" element={<Guard><Shell><MonitorOverview /></Shell></Guard>} />
        <Route path="/monitoring/hosts" element={<Guard><Shell><MonitorHosts /></Shell></Guard>} />
        <Route path="/monitoring/host/:id" element={<Guard><Shell><MonitorDetail /></Shell></Guard>} />
        <Route path="/monitoring/traces" element={<Guard><Shell><MonitorTraces /></Shell></Guard>} />
        <Route path="/monitoring/alerts" element={<Guard><Shell><MonitorAlerts /></Shell></Guard>} />

        <Route path="/k8s" element={<Guard><Shell><K8s /></Shell></Guard>} />

        <Route path="/permissions" element={<Guard><Shell><Permissions /></Shell></Guard>} />
        <Route path="/notify-channels" element={<Guard><Shell><NotifyChannels /></Shell></Guard>} />

        <Route path="/chat" element={<Guard><Shell><ChatBuddy /></Shell></Guard>} />
        <Route path="/providers" element={<Guard><Shell><Providers /></Shell></Guard>} />

        <Route path="/logs/loki" element={<Guard><Shell><LogsView engine="loki" /></Shell></Guard>} />
        <Route path="/logs/es" element={<Guard><Shell><LogsView engine="elasticsearch" /></Shell></Guard>} />
        <Route path="/logs/library" element={<Guard><Shell><LogLibrary /></Shell></Guard>} />
        <Route path="/logs/alerts" element={<Guard><Shell><LogAlerts /></Shell></Guard>} />
        <Route path="/logs/permissions" element={<Guard><Shell><LogPermissions /></Shell></Guard>} />

        <Route path="/datasources" element={<Guard><Shell><DataSources /></Shell></Guard>} />

        <Route path="/aiops" element={<Guard><Shell><AIOps /></Shell></Guard>} />
        <Route path="/request" element={<Guard><Shell><Tickets /></Shell></Guard>} />
        <Route path="/jobs" element={<Guard><Shell><Jobs /></Shell></Guard>} />
        <Route path="/release" element={<Guard><Shell><Release /></Shell></Guard>} />

        <Route path="/" element={<Navigate to="/dashboard" replace />} />
      </Routes>
    </BrowserRouter>
  )
}