import React from 'react';
import { Link, Outlet } from 'react-router-dom';
import { UpdateNotification } from './UpdateNotification';

export const Layout: React.FC = () => {
  return (
    <div className="min-h-screen flex flex-col bg-gray-50">
      <header className="sticky top-0 z-30 bg-white border-b border-gray-200">
        <div className="w-full px-4 sm:px-6">
          <div className="flex justify-between h-14">
            <div className="flex">
              <Link to="/" className="flex-shrink-0 flex items-center gap-4">
                <img 
                  src="https://docs.harvesterhci.io//img/logo_horizontal.svg" 
                  alt="Harvester Logo" 
                  className="h-7"
                />
                <span className="text-gray-900 font-semibold text-base border-l pl-4 border-gray-300">
                  Support Bundle Diagnostic
                </span>
              </Link>
            </div>
          </div>
        </div>
      </header>
      <UpdateNotification />
      <main className="flex-1 flex flex-col">
        <Outlet />
      </main>
    </div>
  );
};
