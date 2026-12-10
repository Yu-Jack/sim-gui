import { BrowserRouter, Routes, Route } from 'react-router-dom';
import { lazy } from 'react';
import { Layout } from './components/Layout';
import { LazyBoundary } from './components/LazyBoundary';
import { WorkspaceList } from './features/workspaces/WorkspaceList';
import { Chat } from './features/chat';

const WorkspaceDetail = lazy(() => import('./features/workspaces/WorkspaceDetail').then(module => ({ default: module.WorkspaceDetail })));
const Admin = lazy(() => import('./features/admin'));

function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<><Layout /><Chat /></>}>
          <Route index element={<WorkspaceList />} />
          <Route path="workspaces/:name" element={<LazyBoundary><WorkspaceDetail /></LazyBoundary>} />
          <Route path="admin" element={<LazyBoundary><Admin /></LazyBoundary>} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

export default App;

