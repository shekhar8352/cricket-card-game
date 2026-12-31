import { Link } from 'react-router-dom'
import { Button } from '../ui/button'
import { EmptyState } from '../ui/chrome'

/** Shown for a link to a match you didn't play in, or one that doesn't exist. */
export function MatchMissing() {
  return (
    <EmptyState
      title="You can’t open this match"
      body="Only the two players in a match can see it, because it shows the calls they made. If you played in it, check that you’re signed in to the right account."
      action={<Link to="/history"><Button>Your matches</Button></Link>}
    />
  )
}
