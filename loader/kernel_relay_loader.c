#include <bpf/libbpf.h>
#include <bpf/bpf.h>
#include <errno.h>
#include <limits.h>
#include <signal.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static volatile sig_atomic_t exiting;
static void on_signal(int sig) { exiting = sig; }

static int reuse_pinned_maps(struct bpf_object *obj, const char *map_dir)
{
	struct bpf_map *map;
	char path[PATH_MAX];

	bpf_object__for_each_map(map, obj) {
		int fd;
		if (snprintf(path, sizeof(path), "%s/%s", map_dir, bpf_map__name(map)) >= (int)sizeof(path)) {
			fprintf(stderr, "map path is too long\n");
			return -ENAMETOOLONG;
		}
		fd = bpf_obj_get(path);
		if (fd < 0) {
			if (errno == ENOENT)
				continue;
			fprintf(stderr, "open pinned map %s: %s\n", path, strerror(errno));
			return -errno;
		}
		if (bpf_map__reuse_fd(map, fd)) {
			fprintf(stderr, "reuse pinned map %s failed\n", path);
			close(fd);
			return -EINVAL;
		}
	}
	return 0;
}

int main(int argc, char **argv)
{
	const char *path = argc > 1 ? argv[1] : "build/kernel_relay_consumer.bpf.o";
	const char *map_dir = argc > 2 ? argv[2] : "/sys/fs/bpf/kernel-relay";
	struct bpf_object *obj = NULL;
	struct bpf_link *link = NULL;
	int err;

	libbpf_set_strict_mode(LIBBPF_STRICT_ALL);
	obj = bpf_object__open_file(path, NULL);
	err = libbpf_get_error(obj);
	if (err) {
		fprintf(stderr, "open %s: %s\n", path, strerror(-err));
		return 1;
	}
	err = reuse_pinned_maps(obj, map_dir);
	if (err) {
		bpf_object__close(obj);
		return 1;
	}
	err = bpf_object__load(obj);
	if (err) {
		fprintf(stderr, "load %s: %s\n", path, strerror(-err));
		bpf_object__close(obj);
		return 1;
	}
	struct bpf_map *ops = bpf_object__find_map_by_name(obj, "kernel_relay_ops");
	if (!ops) {
		fprintf(stderr, "missing struct_ops map kernel_relay_ops\n");
		bpf_object__close(obj);
		return 1;
	}
	link = bpf_map__attach_struct_ops(ops);
	err = libbpf_get_error(link);
	if (err) {
		fprintf(stderr, "attach sched_ext: %s\n", strerror(-err));
		bpf_object__close(obj);
		return 1;
	}

	signal(SIGINT, on_signal);
	signal(SIGTERM, on_signal);
	printf("kernel_relay enabled\n");
	while (!exiting)
		sleep(1);

	bpf_link__destroy(link);
	bpf_object__close(obj);
	printf("kernel_relay disabled\n");
	return 0;
}
