// Shared query for the sidebar search field (top of the content
// sidebar); the object tree renders the results for it.
import { create } from "zustand";

interface SidebarSearchState {
  query: string;
  setQuery: (query: string) => void;
}

export const useSidebarSearch = create<SidebarSearchState>((set) => ({
  query: "",
  setQuery: (query) => set({ query }),
}));
