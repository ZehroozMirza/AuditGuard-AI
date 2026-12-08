// Live workspace: values are read from MongoDB via authenticated same-origin routes.
async function liveWorkspace() {
  const views = {dashboard:'Overview', invoices:'Invoice inbox', upload:'Upload invoice'};
  let pageNumber=1, revision=0;
  const currencyAmount=(value,currency)=>value==null?'Not recorded':`${esc(currency)} ${esc(value)}`;
  const reportLink=id=>`<a class="link" href="#report/${encodeURIComponent(id)}">View invoice report →</a>`;
  async function request(path,options={}) {
    const response=await fetch(path,{...options,headers:{'X-AuditGuard-Request':'1'}});
    const data=await response.json();
    if(!response.ok) throw Error(data.error||'Request failed');
    return data;
  }
  function chart(title,rows,currency) {
    const max=Math.max(1,...rows.map(row=>Math.abs(Number(row.amount))));
    return `<section class="card panel"><h2>${title}</h2>${rows.map(row=>`<div class="supplier-row"><div class="supplier-line"><strong>${esc(row._id.label)}</strong><span>${currencyAmount(row.amount,currency)}</span></div><div class="track"><div class="fill" style="width:${Math.abs(Number(row.amount))/max*100}%"></div></div></div>`).join('')||'<p class="empty">No records</p>'}</section>`;
  }
  function overview(summary) {
    const title=heading('Financial overview','Recorded amounts from saved invoices, grouped by currency.','<a class="btn primary" href="#upload">＋ Upload invoice</a>');
    if(!summary.totals.length)return title+'<div class="card empty">No invoices yet. Upload a document to create your first report.</div>';
    return title+summary.totals.map(t=>{
      const currency=t._id, stats=[['Invoices',t.count],['Invoice value',currencyAmount(t.amount,currency)],['Recorded tax',currencyAmount(t.tax_records?t.tax:null,currency)],['Identified GST',currencyAmount(t.gst_records?t.gst:null,currency)]];
      const months=summary.months.filter(r=>r._id.currency===currency).slice(0,12).reverse();
      return `<h2>${esc(currency)}</h2><div class="grid stats">${stats.map(([label,value])=>`<section class="card stat"><div class="stathead">${label}</div><div class="value">${value}</div></section>`).join('')}</div><div class="grid dashboard-grid">${chart('Invoice value by month',months,currency)}${chart('Largest suppliers',summary.suppliers.filter(r=>r._id.currency===currency).slice(0,5),currency)}</div>`;
    }).join('');
  }
  function inbox(data) {
    return heading('Invoice inbox','Select a saved invoice to review its extraction and audit report.')+`<section class="card panel"><div class="tablewrap"><table><thead><tr><th>Invoice</th><th>Supplier</th><th>Date</th><th>Total</th><th>Report</th></tr></thead><tbody>${data.invoices.map(i=>`<tr><td>${esc(i.invoice_number)}</td><td>${esc(i.supplier?.name)}</td><td>${esc(i.invoice_date)}</td><td>${currencyAmount(i.financials.grand_total,i.currency)}</td><td>${reportLink(i._id)}</td></tr>`).join('')||'<tr><td colspan="5" class="empty">No saved invoices.</td></tr>'}</tbody></table></div><div class="actions"><button class="btn" id="prev" ${pageNumber===1?'disabled':''}>Previous</button><span>Page ${pageNumber}</span><button class="btn" id="next" ${data.more?'':'disabled'}>Next</button></div></section>`;
  }
  function detail(i) {
    const lines=Array.isArray(i.items)?i.items:[];
    const breakdown=[['Subtotal','subtotal'],['Discount','discount'],['Taxable amount','taxable_amount'],['Recorded tax','tax_amount'],['CGST','cgst'],['SGST','sgst'],['IGST','igst'],['Grand total','grand_total']];
    const prices=`<section class="card panel"><h2>Line items</h2><div class="tablewrap"><table><thead><tr><th>Description</th><th>Quantity</th><th>Unit price</th><th>Including tax</th></tr></thead><tbody>${lines.map(item=>`<tr><td>${esc(item?.name)}</td><td>${esc(item?.quantity)}</td><td>${currencyAmount(item?.unit_price,i.currency)}</td><td>${currencyAmount(item?.unit_price_incl_tax,i.currency)}</td></tr>`).join('')||'<tr><td colspan="4">No items recorded</td></tr>'}</tbody></table></div></section>`;
    const financials=`<section class="card panel"><h2>Financial summary</h2>${breakdown.filter(([,field])=>i.financials[field]!=null).map(([label,field])=>`<div class="detailrow">${label}<strong>${currencyAmount(i.financials[field],i.currency)}</strong></div>`).join('')}</section>`;
    return heading(esc(i.invoice_number),esc(i.supplier.name)+' · '+esc(i.invoice_date),'<a class="btn" href="#invoices">← Inbox</a>')+`<div class="grid stats">${[['Supplier',esc(i.supplier.name)],['Customer',esc(i.buyer?.name)],['Subtotal',currencyAmount(i.financials.subtotal,i.currency)],['Invoice total',currencyAmount(i.financials.grand_total,i.currency)]].map(([k,v])=>`<section class="card stat"><h3>${k}</h3><p>${v}</p></section>`).join('')}</div><div class="stack">${prices}${financials}<section class="card panel"><h2>Audit report</h2><p>${esc(i.audit?.status||'Not recorded')}</p>${(Array.isArray(i.audit?.findings)?i.audit.findings:[]).map(f=>`<p>${esc(typeof f==='string'?f:JSON.stringify(f))}</p>`).join('')}<details><summary>Full stored extraction</summary><pre style="white-space:pre-wrap;overflow-wrap:anywhere">${esc(JSON.stringify(i,null,2))}</pre></details></section></div>`;
  }
  async function render() {
    const turn=++revision,route=location.hash.slice(1)||'dashboard',view=route.startsWith('report/')?'report':Object.hasOwn(views,route)?route:'dashboard';
    app.innerHTML=`<div class="shell"><aside class="side"><div class="brand"><span class="logo">◈</span><span class="brand-text">AuditGuard AI</span></div><nav class="nav">${Object.entries(views).map(([id,label])=>`<a class="workspace-link ${view===id?'current':''}" href="#${id}">${label}</a>`).join('')}</nav></aside><main class="main"><header class="topbar"><strong>Invoice intelligence</strong><span>Business workspace</span></header><div class="content" id="work" aria-live="polite">Loading…</div></main></div>`;
    const content=document.querySelector('#work');
    try {
      if(view==='dashboard')content.innerHTML=overview(await request('/api/dashboard'));
      if(view==='invoices') {content.innerHTML=inbox(await request('/api/invoices?page='+pageNumber));content.querySelector('#prev').onclick=()=>{pageNumber--;render()};content.querySelector('#next').onclick=()=>{pageNumber++;render()};}
      if(view==='report')content.innerHTML=detail(await request('/api/invoices/'+encodeURIComponent(route.slice(7))));
      if(view==='upload') {
        content.innerHTML=heading('Upload invoices','Send documents to your configured n8n workflow. Successful reports are saved in the inbox.')+`<form class="card panel stack"><label class="drop">Choose or drop invoice files<input type="file" multiple required accept=".pdf,.png,.jpg,.jpeg,.webp"></label><button class="btn primary">Analyse and save</button><div role="status"></div></form>`;
        const form=content.querySelector('form'), input=form.querySelector('input'), drop=form.querySelector('.drop');
        drop.ondragover=e=>e.preventDefault();drop.ondrop=e=>{e.preventDefault();input.files=e.dataTransfer.files};
        form.onsubmit=async e=>{e.preventDefault();const button=form.querySelector('button'),status=form.querySelector('[role=status]');button.disabled=true;status.textContent='Analysing invoices…';try{const body=new FormData();for(const file of input.files)body.append('files',file);const data=await request('/api/invoices/bulk-upload',{method:'POST',body});status.innerHTML=data.results.map(r=>`<p>${esc(r.name)}: ${esc(r.error||r.message)} ${r.invoice_id?reportLink(r.invoice_id):''}</p>`).join('');pageNumber=1;}catch(err){status.textContent=err.message}finally{button.disabled=false}};
      }
    } catch(err){if(turn===revision)content.textContent=err.message}
  }
  window.addEventListener('hashchange',render);await render();
}
