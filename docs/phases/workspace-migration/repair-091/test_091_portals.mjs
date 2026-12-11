const portals = {customer:['http://abashyaka-m091-customer:3002','/customer/'],merchant:['http://abashyaka-m091-merchant:3001','/merchant/'],admin:['http://abashyaka-m091-admin:3000','/admin/login']};
const results = {};
for (const [name,[base,path]] of Object.entries(portals)) {
  for (let attempt=0; attempt<6; attempt++) {
    try {
      results[name+'_page'] = (await fetch(base+path,{signal:AbortSignal.timeout(5000)})).status;
      results[name+'_repaired_api_proxy'] = (await fetch(base+'/api/v1/healthcare/specializations',{signal:AbortSignal.timeout(5000)})).status;
      break;
    } catch { await new Promise(resolve => setTimeout(resolve,1000)); }
  }
}
console.log(JSON.stringify(results));
process.exitCode = Object.keys(results).length === 6 && Object.values(results).every(status => status === 200) ? 0 : 1;
