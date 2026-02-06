import { useEffect, useRef, useState } from 'react'
import { Badge } from '@/components/ui/badge'

interface WebRTCPlayerProps {
  whepUrl: string
  label?: string
}

export default function WebRTCPlayer({ whepUrl, label }: WebRTCPlayerProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const pcRef = useRef<RTCPeerConnection | null>(null)
  const [status, setStatus] = useState<'idle' | 'connecting' | 'playing' | 'error'>('idle')

  useEffect(() => {
    let cancelled = false

    async function start() {
      setStatus('connecting')
      const pc = new RTCPeerConnection()
      pcRef.current = pc

      pc.addTransceiver('video', { direction: 'recvonly' })
      pc.addTransceiver('audio', { direction: 'recvonly' })

      pc.ontrack = (event) => {
        if (!videoRef.current) return
        const [stream] = event.streams
        if (videoRef.current.srcObject !== stream) {
          videoRef.current.srcObject = stream
        }
      }

      const offer = await pc.createOffer()
      await pc.setLocalDescription(offer)

      const res = await fetch(whepUrl, {
        method: 'POST',
        headers: { 'Content-Type': 'application/sdp' },
        body: offer.sdp
      })

      if (!res.ok) {
        throw new Error(`WHEP failed: ${res.status}`)
      }

      const answerSdp = await res.text()
      if (cancelled) return

      await pc.setRemoteDescription({ type: 'answer', sdp: answerSdp })
      setStatus('playing')
    }

    start().catch(() => setStatus('error'))

    return () => {
      cancelled = true
      if (pcRef.current) {
        pcRef.current.close()
        pcRef.current = null
      }
      if (videoRef.current) {
        videoRef.current.srcObject = null
      }
    }
  }, [whepUrl])

  return (
    <div className="relative">
      <video
        ref={videoRef}
        className="w-full rounded-md bg-black/60"
        autoPlay
        playsInline
        muted
      />
      <div className="absolute left-2 top-2 flex items-center gap-2">
        {label && <Badge variant="muted">{label}</Badge>}
        {status === 'connecting' && <Badge variant="warning">connecting</Badge>}
        {status === 'playing' && <Badge variant="success">live</Badge>}
        {status === 'error' && <Badge variant="danger">error</Badge>}
      </div>
    </div>
  )
}
