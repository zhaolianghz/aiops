import React from 'react'
import { Card, Empty, Typography } from 'antd'

const { Title, Paragraph } = Typography

export default function Placeholder({ title, hint }) {
  return (
    <Card>
      <Title level={4}>{title}</Title>
      <Paragraph type="secondary">{hint || '本模块计划在后续轮次接入。'}</Paragraph>
      <Empty description="暂无内容" />
    </Card>
  )
}