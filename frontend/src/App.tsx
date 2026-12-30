import { Suspense } from 'react'
import { RouterProvider } from 'react-router-dom'
import { router } from './routes'

function App() {
  return <Suspense fallback={<div className="ls-state" role="status">载入中…</div>}><RouterProvider router={router} /></Suspense>
}

export default App
