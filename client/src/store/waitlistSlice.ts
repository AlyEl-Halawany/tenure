import { createAsyncThunk, createSlice } from '@reduxjs/toolkit';
import { api } from '../api';
import type { WaitlistEntry } from '../api/types';

export type WaitlistState = {
  entries: WaitlistEntry[];
  loading: boolean;
  error: string | null;
};

const initialState: WaitlistState = { entries: [], loading: false, error: null };

export const loadWaitlist = createAsyncThunk<WaitlistEntry[]>('waitlist/load', async () => {
  const response = await api.listWaitlist();
  return response.entries;
});

export const joinWaitlist = createAsyncThunk<
  WaitlistEntry,
  { resourceId: string; startsAt: string; endsAt: string }
>('waitlist/join', async (input) =>
  api.joinWaitlist({
    resource_id: input.resourceId,
    starts_at: input.startsAt,
    ends_at: input.endsAt,
  }),
);

export const leaveWaitlist = createAsyncThunk<WaitlistEntry, string>('waitlist/leave', async (id) =>
  api.cancelWaitlist(id),
);

const slice = createSlice({
  name: 'waitlist',
  initialState,
  reducers: {},
  extraReducers: (builder) => {
    builder
      .addCase(loadWaitlist.pending, (state) => {
        state.loading = true;
      })
      .addCase(loadWaitlist.fulfilled, (state, action) => {
        state.loading = false;
        state.entries = action.payload;
      })
      .addCase(loadWaitlist.rejected, (state, action) => {
        state.loading = false;
        state.error = action.error.message ?? 'Could not load the waitlist.';
      })
      .addCase(joinWaitlist.fulfilled, (state, action) => {
        state.entries = [action.payload, ...state.entries];
      })
      .addCase(leaveWaitlist.fulfilled, (state, action) => {
        state.entries = state.entries.map((entry) =>
          entry.id === action.payload.id ? action.payload : entry,
        );
      });
  },
});

export default slice.reducer;
