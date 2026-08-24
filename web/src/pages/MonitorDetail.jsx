import React, { useEffect, useState } from 'react'
import { Card, Descriptions, Spin, Select, Space, Tag } from 'antd'
import ReactECharts from 'echarts-for-react'
import { useParams } from 'react-router-dom'
import { get } from '../api'

export default function MonitorDetail() {
  const { id } = useParams()
  const [data, setData] = useState(null)
  const [hours, setHours] = useState('1')
  const [loading, setLoading] = useState(false)

  async function load() {
    setLoading(true)
    try {
      const r = await get(`/monitoring/agents/${id}/series?hours=${hours}`)
      setData(r)
    } finally { setLoading(false) }
  }
  useEffect(() => { load() }, [id, hours])
  useEffect(() => {
    const t = setInterval(load, 30000)
    return () => clearInterval(t)
  }, [id, hours])

  if (!data) return <Card loading />

  const series = data.series || []
  const x = series.map(p => new Date(p.ts).toLocaleTimeString())

  const option = {
    tooltip: { trigger: 'axis' },
    legend: { data: ['CPU %', '内存 %', '磁盘 %'] },
    grid: { left: 50, right: 20, top: 40, bottom: 30 },
    xAxis: { type: 'category', data: x, axisLabel: { rotate: 0 } },
    yAxis: { type: 'value', max: 100, axisLabel: { formatter: '{value}%' } },
    series: [
      { name: 'CPU %', type: 'line', data: series.map(p => p.cpu), smooth: true, showSymbol: false, lineStyle: { color: '#1677ff' }, areaStyle: { color: 'rgba(22,119,255,0.15)' } },
      { name: '内存 %', type: 'line', data: series.map(p => p.memory), smooth: true, showSymbol: false, lineStyle: { color: '#52c41a' }, areaStyle: { color: 'rgba(82,196,26,0.15)' } },
      { name: '磁盘 %', type: 'line', data: series.map(p => p.disk), smooth: true, showSymbol: false, lineStyle: { color: '#faad14' }, areaStyle: { color: 'rgba(250,173,20,0.15)' } },
    ],
  }

  return (
    <Spin spinning={loading}>
      <Card title={`主机详情 · ${data.host?.name}`} extra={
        <Select value={hours} onChange={setHours} style={{ width: 140 }}
          options={[
            { value: '1', label: '最近 1 小时' },
            { value: '6', label: '最近 6 小时' },
            { value: '24', label: '最近 24 小时' },
          ]} />
      }>
        <Descriptions column={4} size="small" bordered style={{ marginBottom: 16 }}>
          <Descriptions.Item label="IP">{data.host?.private_ip}</Descriptions.Item>
          <Descriptions.Item label="区域">{data.host?.region}</Descriptions.Item>
          <Descriptions.Item label="Agent">{data.host?.agent_version}</Descriptions.Item>
          <Descriptions.Item label="状态">
            <Tag color={data.host?.status === 'Running' ? 'green' : 'default'}>{data.host?.status}</Tag>
          </Descriptions.Item>
          <Descriptions.Item label="当前 CPU">{data.host?.cpu_usage?.toFixed?.(1)}%</Descriptions.Item>
          <Descriptions.Item label="当前内存">{data.host?.mem_usage?.toFixed?.(1)}%</Descriptions.Item>
          <Descriptions.Item label="当前磁盘">{data.host?.disk_usage?.toFixed?.(1)}%</Descriptions.Item>
          <Descriptions.Item label="最近心跳">{data.host?.last_heartbeat ? new Date(data.host.last_heartbeat).toLocaleString() : '-'}</Descriptions.Item>
        </Descriptions>
        {series.length === 0 ? (
          <div style={{ textAlign: 'center', padding: 60, color: '#8c8c8c' }}>
            暂无历史数据（等待 Agent 心跳上报，时序点会陆续入库）
          </div>
        ) : (
          <ReactECharts option={option} style={{ height: 400 }} />
        )}
      </Card>
    </Spin>
  )
}