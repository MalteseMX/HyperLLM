import { BrowserRouter, Route, Routes } from 'react-router'

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="*" element={<main className="p-6"><h1 className="text-xl font-semibold">HyperLLM</h1></main>} />
      </Routes>
    </BrowserRouter>
  )
}

export default App
