// psql treats PGDATABASE as a database name. Pass the connection URI via --dbname.
export function psqlConnection(url) {
  const target = new URL(url);
  const env = {};
  if (target.username) env.PGUSER = decodeURIComponent(target.username);
  if (target.password) env.PGPASSWORD = decodeURIComponent(target.password);
  target.username = "";
  target.password = "";
  // libpq treats "+" literally and accepts credentials in the query.
  const options = new URLSearchParams(target.search.replaceAll("+", "%2B"));
  if (options.has("sslpassword")) throw new Error("psql_sslpassword_on_command_line");
  if (options.has("user")) env.PGUSER = options.get("user");
  if (options.has("password")) env.PGPASSWORD = options.get("password");
  options.delete("user");
  options.delete("password");
  target.search = options.toString().replaceAll("+", "%20");
  return { args: ["--dbname", target.href], env };
}
