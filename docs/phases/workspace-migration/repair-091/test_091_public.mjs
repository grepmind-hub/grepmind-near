const base = 'http://abashyaka-m091-api:8080';
const paths = {
  health:'/healthz', categories:'/api/v1/categories', local_services:'/api/v1/services/categories',
  search:'/api/v1/search?q=doctor', healthcare_specializations:'/api/v1/healthcare/specializations',
  healthcare_doctors:'/api/v1/healthcare/doctors', healthcare_camps:'/api/v1/healthcare/camps',
  grocery:'/api/v1/catalog/products?vertical=grocery&city=Jajpur', food:'/api/v1/catalog/products?vertical=food&city=Jajpur',
  home:'/api/v1/experience/home', recommendations:'/api/v1/experience/recommendations'
};
const results = {};
for (const [name,path] of Object.entries(paths)) {
  try { results[name] = (await fetch(base + path,{signal:AbortSignal.timeout(10000)})).status; }
  catch { results[name] = 'network_error'; }
}
console.log(JSON.stringify(results));
process.exitCode = Object.values(results).every(x => x === 200) ? 0 : 1;
