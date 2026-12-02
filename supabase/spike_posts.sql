create table if not exists public.spike_posts (
  id uuid primary key default gen_random_uuid(),
  source_url text,
  shared_text text,
  status text not null default 'queued',
  created_at timestamptz not null default now()
);

alter table public.spike_posts enable row level security;

-- Intentionally no policies: only the Edge Function's service role can read/write.
