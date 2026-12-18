import { Text } from '@fluentui/react-components'
import type { Outgoing } from '../../api/types'
import './hosting.css'

/** A request that is about to be sent: method and address, the JSON body (built by Go, never holding a token) and whose token it uses. */
export function OutgoingPreview({ outgoing, account }: { outgoing: Outgoing; account: string }) {
  return (
    <div className="outgoing">
      <Text className="mono outgoing-line">{outgoing.method} {outgoing.url}</Text>
      <pre className="outgoing-body">{outgoing.body}</pre>
      <Text className="muted">{account ? `Sent as ${account}` : 'Sent without a token'}</Text>
    </div>
  )
}
