'use client';

import { useCallback, useEffect, useState } from 'react';
import axios from 'axios';
import { Alert, Box, Button, Chip, Paper, Stack, TextField, Typography } from '@mui/material';

type Resource = { id: string; type: string; path: string };
type Proposal = { id: string; action: string; username: string; relation: string; path: string; reason: string };

export default function AgentPanel({ api, token, version }: { api: string; token: string; version: number }) {
  const [resources, setResources] = useState<Resource[]>([]);
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [prompt, setPrompt] = useState('');
  const [reply, setReply] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const config = useCallback(() => ({ headers: { Authorization: `Bearer ${token}` } }), [token]);

  const fail = (e: unknown) =>
    setError((axios.isAxiosError(e) && e.response?.data?.error) || 'Request failed');

  const refresh = useCallback(async () => {
    try {
      const [r, p] = await Promise.all([
        axios.get(`${api}/resources`, config()),
        axios.get(`${api}/proposals`, config()),
      ]);
      setResources(r.data.resources);
      setProposals(p.data.proposals);
    } catch (e) {
      fail(e);
    }
  }, [api, config]);

  useEffect(() => {
    refresh();
  }, [refresh, version]);

  const ask = async () => {
    setBusy(true);
    setError('');
    setReply('');
    try {
      const res = await axios.post(`${api}/agent`, { message: prompt }, config());
      setReply(res.data.reply);
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };

  const decide = async (id: string, verb: 'approve' | 'reject') => {
    setError('');
    try {
      await axios.post(`${api}/proposals/${id}/${verb}`, null, config());
    } catch (e) {
      fail(e);
    }
    refresh();
  };

  // Everything shown here is rendered as text by React, including model output and file names.
  return (
    <Box sx={{ mt: 3 }}>
      <Typography variant="h6">Permission assistant</Typography>
      <TextField
        fullWidth
        multiline
        margin="normal"
        label="e.g. Let bob read handbook/public"
        value={prompt}
        onChange={(e) => setPrompt(e.target.value)}
        slotProps={{ htmlInput: { maxLength: 500 } }}
      />
      <Button fullWidth variant="contained" onClick={ask} disabled={busy || !prompt.trim()}>
        {busy ? 'Working…' : 'Ask'}
      </Button>
      {reply && <Alert severity="info" sx={{ mt: 2, whiteSpace: 'pre-wrap' }}>{reply}</Alert>}
      {error && <Alert severity="error" sx={{ mt: 2 }}>{error}</Alert>}

      {proposals.length > 0 && (
        <Typography variant="subtitle1" sx={{ mt: 3 }}>Waiting for your approval</Typography>
      )}
      {proposals.map((p) => (
        <Paper key={p.id} variant="outlined" sx={{ p: 2, mt: 1 }}>
          <Typography>
            <strong>{p.action}</strong> {p.relation} — user <strong>{p.username}</strong> on <code>{p.path}</code>
          </Typography>
          <Typography variant="body2" color="text.secondary">{p.reason}</Typography>
          <Stack direction="row" spacing={1} sx={{ mt: 1 }}>
            <Button size="small" variant="contained" onClick={() => decide(p.id, 'approve')}>Approve</Button>
            <Button size="small" onClick={() => decide(p.id, 'reject')}>Reject</Button>
          </Stack>
        </Paper>
      ))}

      <Typography variant="subtitle1" sx={{ mt: 3 }}>Your files</Typography>
      {resources.length === 0 && <Typography color="text.secondary">Nothing yet. Upload a zip.</Typography>}
      {resources.map((r) => (
        <Box key={r.id} sx={{ display: 'flex', gap: 1, alignItems: 'center', mt: 0.5 }}>
          <Chip size="small" label={r.type === 'directory' ? 'dir' : 'file'} />
          <Typography variant="body2">{r.path}</Typography>
        </Box>
      ))}
    </Box>
  );
}
