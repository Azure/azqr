import { createContext, useContext, useEffect } from 'react'

// SessionTitleContext carries the session label so session views can include it in the title.
export const SessionTitleContext = createContext<string | undefined>(undefined)

// usePageTitle sets document.title to "<title> · <session label> · azqr" while the view is mounted.
export function usePageTitle(title: string) {
  const session = useContext(SessionTitleContext)
  const full = [title, session, 'azqr'].filter(Boolean).join(' · ')
  useEffect(() => {
    document.title = full
  }, [full])
}
