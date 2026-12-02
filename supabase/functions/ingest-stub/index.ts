import { createClient } from "https://esm.sh/@supabase/supabase-js@2";

const corsHeaders = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Headers": "content-type, x-app-token",
  "Access-Control-Allow-Methods": "POST, OPTIONS",
};

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { ...corsHeaders, "content-type": "application/json" },
  });
}

Deno.serve(async (request) => {
  if (request.method === "OPTIONS") {
    return new Response("ok", { headers: corsHeaders });
  }

  if (request.method !== "POST") {
    return json({ error: "method not allowed" }, 405);
  }

  const expectedToken = Deno.env.get("APP_TOKEN") ?? "";
  const providedToken = request.headers.get("x-app-token") ?? "";
  if (!expectedToken || providedToken !== expectedToken) {
    return json({ error: "unauthorized" }, 401);
  }

  let body: { url?: string; text?: string };
  try {
    body = await request.json();
  } catch {
    return json({ error: "invalid json" }, 400);
  }

  if (!body.url && !body.text) {
    return json({ error: "url or text required" }, 400);
  }

  const supabase = createClient(
    Deno.env.get("SUPABASE_URL")!,
    Deno.env.get("SUPABASE_SERVICE_ROLE_KEY")!,
  );

  const { data, error } = await supabase
    .from("spike_posts")
    .insert({
      source_url: body.url ?? null,
      shared_text: body.text ?? null,
      status: "queued",
    })
    .select("id")
    .single();

  if (error) {
    console.error("insert failed", error);
    return json({ error: error.message }, 500);
  }

  console.log("spike post received", data.id, body.url ?? "");
  return json({ ok: true, id: data.id });
});
