const origin = process.env.KENRI_PRODUCTION_URL?.replace(/\/$/, "");
if (!/^https:\/\/[a-z0-9][a-z0-9.-]*\.[a-z]{2,}$/i.test(origin ?? "")) {
  throw new Error("Set KENRI_PRODUCTION_URL to the HTTPS origin of the production site.");
}

if (!process.argv.includes("--check-config")) {
  const key = process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY;
  if (!/^sb_publishable_[A-Za-z0-9_-]+$/.test(key ?? "")) {
    throw new Error("The workspace smoke check requires the Supabase publishable key.");
  }

  const fetchRoute = (path, headers) => fetch(`${origin}${path}`, {
    headers, redirect: "error", signal: AbortSignal.timeout(10000),
  });

  async function verifyDeployment() {
    const headers = { apikey: key };
    const [dashboard, publicListings, privateProposals, savedPrograms] = await Promise.all([
      fetchRoute("/workspace/"),
      fetchRoute("/workspace-api/rest/v1/workspace_live_programs?select=id&limit=1", headers),
      fetchRoute("/workspace-api/rest/v1/workspace_proposals?select=id&limit=1", headers),
      fetchRoute("/workspace-api/rest/v1/workspace_saved_programs?select=program_key&limit=1", headers),
    ]);
    if (!dashboard.ok || !(await dashboard.text()).includes("Workspace dashboard")) {
      throw new Error("The production workspace page is unavailable.");
    }
    if (!publicListings.ok || !Array.isArray(await publicListings.json().catch(() => null))) {
      throw new Error("The production public catalog route did not return listing data.");
    }
    if (![privateProposals, savedPrograms].every(({ status }) => status === 401 || status === 403)) {
      throw new Error("Production must deny signed-out requests to private workspace data.");
    }
  }

  for (let attempt = 1; ; attempt += 1) {
    try {
      await verifyDeployment();
      console.log("Production workspace is reachable. Public catalog access and private data denial passed.");
      break;
    } catch (error) {
      if (attempt === 3) throw error;
      await new Promise((resolve) => setTimeout(resolve, 3000));
    }
  }
}
