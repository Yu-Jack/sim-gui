import { BrowserRouter, Routes, Route } from 'react-router-dom';
import { Layout } from './components/Layout';
import { WorkspaceList } from './features/workspaces/WorkspaceList';
import { WorkspaceDetail } from './features/workspaces/WorkspaceDetail';
import { Chat } from './features/chat';

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<><Layout /><Chat /></>}>
          <Route index element={<WorkspaceList />} />
          <Route path="workspaces/:name" element={<WorkspaceDetail />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

export default App;

