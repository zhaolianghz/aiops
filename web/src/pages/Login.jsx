import React, { useState } from 'react'
import { Card, Form, Input, Button, message } from 'antd'
import { useNavigate } from 'react-router-dom'
import { post, setToken } from '../api'

export default function Login() {
  const [loading, setLoading] = useState(false)
  const nav = useNavigate()
  const onFinish = async (v) => {
    setLoading(true)
    try {
      const res = await post('/auth/login', v)
      setToken(res.token)
      nav('/servers')
    } catch (e) {
      message.error('登录失败：' + e.message)
    } finally {
      setLoading(false)
    }
  }
  return (
    <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh', background: '#f0f2f5' }}>
      <Card title="AIOps 运维平台" style={{ width: 360 }}>
        <Form onFinish={onFinish}>
          <Form.Item name="username" rules={[{ required: true }]}>
            <Input placeholder="用户名" />
          </Form.Item>
          <Form.Item name="password" rules={[{ required: true }]}>
            <Input.Password placeholder="密码" />
          </Form.Item>
          <Button type="primary" htmlType="submit" block loading={loading}>登录</Button>
        </Form>
      </Card>
    </div>
  )
}
