import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { api } from '../api';
import type { Resource } from '../api/types';

export type ResourcesState = {
  items: Resource[];
  loading: boolean;
  error: string | null;
};

const initialState: ResourcesState = { items: [], loading: false, error: null };

export const loadResources = createAsyncThunk<Resource[]>('resources/load', async () => {
  const response = await api.listResources();
  return response.resources;
});

const slice = createSlice({
  name: 'resources',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(loadResources.pending, (state) => {
        state.loading = true;
        state.error = null;
      })
      .addCase(loadResources.fulfilled, (state, action) => {
        state.loading = false;
        state.items = action.payload;
      })
      .addCase(loadResources.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Could not load resources.';
      });
  },
});

export default slice.reducer;
