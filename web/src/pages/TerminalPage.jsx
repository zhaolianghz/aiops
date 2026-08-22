import React, { useEffect, useRef } from 'react'
import { useParams, useLocation } from 'react-router-dom'
import { Terminal } from '@xterm/xterm'
import '@xterm/xterm/css/xterm.css'
import { getToken } from '../api'

// 服务器 SSH 终端 / 容器 exec 终端，通过 WebSocket 代理到后端
export default function TerminalPage({ mode }) {
  const ref = useRef(null)
  const params = useParams()
  const loc = useLocation()

  useEffect(() => {
    const term = new Terminal({ fontSize: 14, cols: 120, rows: 40, cursorBlink: true })
    term.open(ref.current)

    let url
    if (mode === 'server') {
      url = `/api/v1/terminal/server/${params.id}?token=${getToken()}`
    } else {
      const [, cluster, ns, pod, container] = loc.pathname.split('/')
      url = `/api/v1/terminal/cluster/${cluster}/ns/${ns}/pod/${pod}/container/${container}?token=${getToken()}`
    }
    url = (location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + url
    const ws = new WebSocket(url)
    ws.binaryType = 'arraybuffer'
    term.writeln('\x1b[36m正在建立连接...\x1b[0m')

    ws.onopen = () => { term.clear(); term.writeln('\x1b[32m已连接\x1b[0m') }
    ws.onmessage = (e) => term.write(new Uint8Array(e.data))
    ws.onclose = () => term.writeln('\r\n\x1b[31m连接已关闭\x1b[0m')
    term.onData((data) => { if (ws.readyState === 1) ws.send(new TextEncoder().encode(data)) })

    return () => { ws.close(); term.dispose() }
  }, [])

  return <div>
    <div ref={ref} style={{ background: '#1e1e1e', padding: 8, borderRadius: 4 }} />
  </div>
}
