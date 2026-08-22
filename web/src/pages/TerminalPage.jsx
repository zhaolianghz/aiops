import React, { useEffect, useRef } from 'react'
import { useParams, useLocation } from 'react-router-dom'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { getToken } from '../api'

// 服务器 SSH 终端 / 容器 exec 终端，通过 WebSocket 代理到后端
export default function TerminalPage({ mode }) {
  const ref = useRef(null)
  const params = useParams()
  const loc = useLocation()

  useEffect(() => {
    const term = new Terminal({ fontSize: 14, cursorBlink: true })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(ref.current)
    fit.fit()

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
    // 动态 resize：发送 [1, cols LE16, rows LE16]
    term.onResize(({ cols, rows }) => {
      if (ws.readyState !== 1) return
      const b = new Uint8Array(5)
      b[0] = 1
      b[1] = cols & 0xff; b[2] = (cols >> 8) & 0xff
      b[3] = rows & 0xff; b[4] = (rows >> 8) & 0xff
      ws.send(b)
    })
    const ro = new ResizeObserver(() => term.fit ? term.fit() : null)
    if (ref.current) ro.observe(ref.current)

    return () => { ws.close(); term.dispose(); ro.disconnect() }
  }, [])

  return <div>
    <div ref={ref} style={{ background: '#1e1e1e', padding: 8, borderRadius: 4 }} />
  </div>
}
