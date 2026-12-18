project('grpc', 'cpp', version : '0.1')

includes  = include_directories('..')
boost     = dependency('boost', modules : ['unit_test_framework', 'system', 'filesystem'])
protobuf  = dependency('protobuf', required : true)
grpc      = dependency('grpc++', required : true)
agrpc     = dependency('asio-grpc', required : true)

protoc    = find_program('protoc', required : true)
plugin    = find_program('grpc_cpp_plugin', required : true)

protoc    = generator(protoc, output : ['@BASENAME@.pb.cc', '@BASENAME@.pb.h', '@BASENAME@.grpc.pb.cc', '@BASENAME@.grpc.pb.h'],
            arguments : ['--proto_path=@CURRENT_SOURCE_DIR@', '--cpp_out=@BUILD_DIR@', '--grpc_out=@BUILD_DIR@', '--plugin=protoc-gen-grpc='+plugin.full_path(), '@INPUT@'])
play_src  = protoc.process('Play.proto')
play_lib  = static_library('play', play_src)
play_dep  = declare_dependency(link_with : play_lib, include_directories: play_lib.private_dir_include())

# grpc with python
python    = find_program('python', required : true)
py_gen    = custom_target('grpc_python_stubs',
    input: 'Play.proto',
    output: ['Play_pb2.py', 'Play_pb2_grpc.py'],
    command: [python, '-m', 'grpc_tools.protoc', '--python_out=@OUTDIR@', '--grpc_python_out=@OUTDIR@', '-I..', '@INPUT@'],
)
py_dep = declare_dependency(sources: py_gen)

# generate server/client from protofile
my_gen   = find_program('generator.py', required : true, dirs: meson.current_source_dir())
gen_src = []
foreach name : ['Play.proto']
    hpp_name = name.replace('.proto','-generated.hpp')
    gen_src += custom_target(hpp_name,
               depend_files : files('generator.py', 'grpc.j2', name),
               output       : hpp_name,
               input        : name,
               command      : [my_gen, '@INPUT@', '@OUTPUT@'])
endforeach

# for golang
protoc_bin = find_program('protoc', required: true)
protoc_gen_go = find_program('protoc-gen-go', required: true)
protoc_gen_go_grpc = find_program('protoc-gen-go-grpc', required: true)
go = find_program('go', required: true)

go_gen = custom_target('go-gen', input: 'Play.proto', output: ['Play.pb.go', 'Play_grpc.pb.go'],
  command: [
    'sh', '-c',
    '"$1" --proto_path="$2" --go_out="$3" --go_opt=paths=source_relative --go-grpc_out="$3" --go-grpc_opt=paths=source_relative "$4" && printf "module play-bench/pb\n\ngo 1.23\n" > "$3/go.mod"',
    '--',
    protoc_bin,
    '@CURRENT_SOURCE_DIR@',
    '@OUTDIR@',
    '@INPUT@',
  ],
)
go_bench = custom_target('go-bench',
    input: ['go-bench.go', 'go.mod'], depends: go_gen, output: 'go-bench', build_by_default: true,
    command: [go, 'build', '-C', '@CURRENT_SOURCE_DIR@', '-o', meson.current_build_dir()+'/go-bench' , 'go-bench.go', ],
)
# go end

a = executable('a.out', 'test.cpp', gen_src, dependencies : [boost, play_dep, protobuf, grpc, agrpc, py_dep], include_directories : includes)
test('basic', a, args : ['-l', 'all'])

# meson test --benchmark -v
benchmark = dependency('benchmark', required : true)
b  = executable('b.out',  'benchmark.cpp', dependencies : [boost, play_dep, protobuf, grpc, agrpc, benchmark], include_directories : includes)
benchmark('perf', b, timeout : 90,
          args : ['--benchmark_min_time=10','--benchmark_color=true', '--benchmark_counters_tabular=true'])
