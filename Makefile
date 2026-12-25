SHELL = /bin/bash

#SCRIPT_DIR         = $(shell pwd)/etc/script
#请选择golang版本
BUILD_IMAGE_SERVER  = golang:1.26.10
#请选择node版本
BUILD_IMAGE_WEB     = node:22
#项目名称
PROJECT_NAME        = github.com/flipped-aurora/gin-vue-admin/server
#配置文件目录
CONFIG_FILE         = config.yaml
#镜像仓库命名空间
IMAGE_NAME          = gva
#镜像地址
REPOSITORY          = registry.cn-hangzhou.aliyuncs.com/${IMAGE_NAME}
#镜像版本
TAGS_OPT           ?= latest
PLUGIN             ?= email

#容器环境前后端共同打包
build: build-web build-server
	docker run --name build-local --rm -v $(shell pwd):/go/src/${PROJECT_NAME} -w /go/src/${PROJECT_NAME} ${BUILD_IMAGE_SERVER} make build-local

#容器环境打包前端
build-web:
	docker run --name build-web-local --rm -v $(shell pwd):/go/src/${PROJECT_NAME} -w /go/src/${PROJECT_NAME} ${BUILD_IMAGE_WEB} make build-web-local

#容器环境打包后端
build-server:
	docker run --name build-server-local --rm -v $(shell pwd):/go/src/${PROJECT_NAME} -w /go/src/${PROJECT_NAME} ${BUILD_IMAGE_SERVER} make build-server-local

#构建web镜像
build-image-web:
	@cd web/ && docker build -t ${REPOSITORY}/web:${TAGS_OPT} .

#构建server镜像
build-image-server:
	@cd server/ && docker build -t ${REPOSITORY}/server:${TAGS_OPT} .

#本地环境打包前后端
build-local:
	if [ -d "build" ];then rm -rf build; else echo "OK!"; fi \
	&& if [ -f "/.dockerenv" ];then echo "OK!"; else  make build-web-local && make build-server-local; fi \
	&& mkdir build && cp -r web/dist build/ && cp server/server build/ && cp -r server/resource build/resource

#本地环境打包前端
build-web-local:
	@cd web/ && ../deploy/with-build-temp.sh bash -c 'npm ci --ignore-scripts --no-audit --no-fund && npm run build'

#本地环境打包后端
build-server-local:
	@cd server/ && if [ -f "server" ];then rm -rf server; else echo "OK!"; fi \
	&& go env -w GO111MODULE=on && go env -w GOPROXY=https://goproxy.cn,direct \
	&& go env -w CGO_ENABLED=0 && go env && ../deploy/with-build-temp.sh go mod tidy \
	&& ../deploy/with-build-temp.sh go build -ldflags "-B 0x$(shell head -c20 /dev/urandom|od -An -tx1|tr -d ' \n') -X main.Version=${TAGS_OPT}" -v

#打包前后端二合一镜像
image: build
	docker build -t ${REPOSITORY}/gin-vue-admin:${TAGS_OPT} -f deploy/docker/Dockerfile .

#尝鲜版
images: build build-image-web build-image-server
	docker build -t ${REPOSITORY}/all:${TAGS_OPT} -f deploy/docker/Dockerfile .

#swagger 文档生成
doc:
	@cd server && ../deploy/with-build-temp.sh swag init

.PHONY: test-build-cleanup
test-build-cleanup:
	@python3 -B deploy/test_build_cleanup.py

#插件快捷打包： make plugin PLUGIN="这里是插件文件夹名称,默认为email"
plugin: export PLUGIN := $(PLUGIN)
plugin:
	@TMPDIR="$$PWD" deploy/with-build-temp.sh bash -ec '\
		case "$$PLUGIN" in ""|.|..|*/*|-*) echo "请指定插件目录名" >&2; exit 2;; esac; \
		server="server/plugin/$$PLUGIN"; web="web/src/plugin/$$PLUGIN"; \
		if [[ ! -d "$$server" && ! -d "$$web" ]]; then echo "未找到插件 $$PLUGIN" >&2; exit 1; fi; \
		stage="$$TMPDIR/$$PLUGIN"; \
		mkdir -p "$$stage"/{server/plugin,web/plugin}; \
		if [[ -d "$$server" ]]; then cp -r "$$server" "$$stage/server/plugin/"; fi; \
		if [[ -d "$$web" ]]; then cp -r "$$web" "$$stage/web/plugin/"; fi; \
		(cd "$$TMPDIR" && zip -r "$$PLUGIN.zip" "$$PLUGIN"); \
		mv -- "$$TMPDIR/$$PLUGIN.zip" .'
