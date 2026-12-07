// Avoid hashed CSS classes, which change between builds.
// eslint-disable-next-line no-unused-expressions
(expectedID) => {
  const main = document.querySelector("main");
  if (!main) return null;
  const link = Array.from(main.querySelectorAll('a[href*="/jobs/view/"]')).find(
    (a) => a.href.match(/\/jobs\/view\/(\d+)/)?.[1] === expectedID,
  );
  if (
    !link ||
    new URL(location.href).searchParams.get("currentJobId") !== expectedID
  )
    return null;
  const section = (title) => {
    const heading = Array.from(main.querySelectorAll("h2")).find(
      (h) => h.textContent.trim() === title,
    );
    let node = heading?.parentElement;
    while (
      node &&
      node !== main &&
      !node.querySelector('[data-testid="expandable-text-box"]')
    )
      node = node.parentElement;
    return node === main ? null : node;
  };
  const about = section("About the job");
  const description = about?.querySelector(
    '[data-testid="expandable-text-box"]',
  );
  if (!description) return null;
  let header = link.parentElement;
  while (
    header &&
    header !== main &&
    !header.querySelector(
      '[aria-label="Apply on company website"], [aria-label*="Easy Apply"], [aria-label="Save the job"]',
    )
  )
    header = header.parentElement;
  if (!header || header === main) return null;
  const clean = (value) =>
    value?.replace(/\n[ \t]*\n(?:[ \t]*\n)+/g, "\n\n").trim() || "";
  const paragraphs = Array.from(header.querySelectorAll("p")).map((p) =>
    clean(p.innerText),
  );
  const metadata =
    paragraphs.find(
      (t) => /(?:ago|applicant|clicked apply)/i.test(t) && t.includes("·"),
    ) || "";
  const parts = metadata.split("·").map((s) => s.trim());
  const companyLink = header.querySelector('a[href*="/company/"]');
  const company = section("About the company");
  const companyLines =
    company?.innerText
      .split("\n")
      .map((t) => t.trim())
      .filter((t) => t && t !== "•") || [];
  const sizeIndex = companyLines.findIndex((t) =>
    /^[\d,+–-]+\s+employees$/.test(t),
  );
  const apply = header.querySelector(
    'a[aria-label="Apply on company website"], button[aria-label="Apply on company website"], a[aria-label*="Easy Apply"], button[aria-label*="Easy Apply"]',
  );
  let externalURL = "";
  if (apply?.tagName === "A") {
    const url = new URL(apply.href);
    const target =
      url.hostname === "www.linkedin.com" && url.pathname === "/safety/go/"
        ? url.searchParams.get("url")
        : url.href;
    if (target && /^https?:\/\//.test(target)) externalURL = target;
  }
  const labels = Array.from(header.querySelectorAll("a,button")).map((e) =>
    e.innerText.trim(),
  );
  const text = clean(description.innerText).replace(/\s*…\s*more\s*$/, "");
  const card = main.querySelector(
    '[role="button"][componentkey="job-card-component-ref-' + expectedID + '"]',
  );
  return {
    source_id: expectedID,
    title: clean(link.textContent),
    company_name: clean(companyLink?.innerText),
    company_source_id: companyLink
      ? new URL(companyLink.href).pathname.split("/")[2]
      : "",
    company_url: companyLink
      ? new URL(companyLink.href).href
      : "",
    company_industry: sizeIndex > 0 ? companyLines[sizeIndex - 1] : "",
    company_size_text: sizeIndex >= 0 ? companyLines[sizeIndex] : "",
    company_loaded: !!company,
    location_text: parts[0] || "",
    workplace_type:
      labels
        .find((t) => /^(On-site|Hybrid|Remote)$/.test(t))
        ?.toLowerCase()
        .replace("-", "_") || "",
    employment_type:
      labels
        .find((t) =>
          /^(Full-time|Part-time|Contract|Temporary|Internship|Volunteer|Other)$/.test(
            t,
          ),
        )
        ?.toLowerCase()
        .replace("-", "_") || "",
    posted_text: parts.find((t) => /ago|just now/i.test(t)) || "",
    is_reposted: /Reposted/i.test(metadata),
    is_promoted: /Promoted/i.test(header.innerText),
    is_verified:
      !!header.querySelector('[aria-label="Verified job"]') ||
      /Verified job/.test(card?.innerText || ""),
    applicant_activity_text:
      parts.find((t) => /applicant|clicked apply/i.test(t)) || "",
    description_text: text,
    // Defer salary interpretation to evaluation.
    compensation_text: text
      .split("\n")
      .filter(
        (t) =>
          /(?:salary|compensation|base|salaris)/i.test(t) && /[€$£]/.test(t),
      )
      .join("\n"),
    application_method: apply
      ? /Easy Apply/i.test(apply.getAttribute("aria-label"))
        ? "easy_apply"
        : "external"
      : "unknown",
    application_button_label: apply?.getAttribute("aria-label") || "",
    external_url: externalURL,
  };
};
