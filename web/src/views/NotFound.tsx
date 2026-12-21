import { Link as RouterLink } from 'react-router-dom'
import { Link, Typography } from '@mui/material'
import { PageHeader } from '../components/common'
import { usePageTitle } from '../usePageTitle'

export function NotFound() {
  usePageTitle('Page not found')
  return (
    <>
      <PageHeader title="Page not found" />
      <Typography>
        <Link component={RouterLink} to="/">
          Back to sessions
        </Link>
      </Typography>
    </>
  )
}
