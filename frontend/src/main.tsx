import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Toaster } from 'sonner'
import '@fontsource-variable/inter'
import '@fontsource-variable/manrope'
import { App } from './app/App'
import { ThemeProvider } from './app/theme'
import { api, ApiError } from './api/client'
import './styles.css'

const cache = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15000,
      retry: (attempt, error) =>
        attempt < 1 && (!(error instanceof ApiError) || error.status === 0 || error.status >= 500),
    },
  },
})
cache.setQueryDefaults(['project'], { gcTime: 0 })
api.subscribe((active) => {
  if (!active) {
    void cache.cancelQueries()
    cache.clear()
  }
})
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={cache}>
      <ThemeProvider>
        <App />
        <Toaster position="bottom-right" closeButton toastOptions={{ className: 'support-toast' }} />
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
)
