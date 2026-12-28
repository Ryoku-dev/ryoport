package remote

// macOS has no /proc or GNU timeout. Collect its native host metrics before
// the Linux probe, and leave Linux services and container discovery alone.
// Available memory estimates reclaimable pages; purgeable pages overlap these lists.
const macosProbeScript = `
echo "host=$(uname -n)"
echo "kernel=$(uname -r)"
echo "distro=macOS $(sw_vers -productVersion)"
boot=$(sysctl -n kern.boottime | awk -F'[=,]' '{gsub(/ /,"",$2); print $2}')
now=$(date +%s)
echo "uptime_s=$((now-boot))"
echo "cpus=$(sysctl -n hw.logicalcpu)"
sysctl -n vm.loadavg | awk '{print "load1="$2; print "load5="$3; print "load15="$4}'
sysctl -n hw.memsize | awk '{printf "mem_total_kb=%.0f\n",$1/1024}'
vm_stat | awk '/page size of/{sub(/.*page size of /,""); sub(/ bytes.*/,""); page=$0}
/Pages (free|inactive|speculative):/{gsub(/\./,"",$NF); pages+=$NF}
END{if(page>0) printf "mem_avail_kb=%.0f\n",pages*page/1024}'
top -l 2 -n 0 -s 1 2>/dev/null | awk '/^CPU usage:/{used=$3+$5; seen=1}END{if(seen) print "cpu_pct="used}'
df -P -k / | awk 'NR==2{print "disk_total_kb="$2; print "disk_used_kb="$3; print "disk_avail_kb="$4; print "disk_pct="$5; print "volume.101="$2"|"$3"|"$5"||/"}'
echo "logins=$(who | wc -l)"
ps -A -o pcpu=,comm= | sort -nr | awk 'NR<=3{printf "top%d=%s:%s\n",NR,$2,$1}'
echo "ok=1"
`
