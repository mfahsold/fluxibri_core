"""Build a Sand3D scene inside the isolated Blender container."""

import ast
import math
from pathlib import Path
import sys

import bpy
from mathutils import Vector
from PIL import Image, ImageDraw

sys.path.insert(0, '/opt/sand3d')
import sand3d

PREVIEW_SIZE = 512
MAX_PREVIEW_TRIANGLES = 150_000


def build_scene(source):
    if bpy.app.version[:2] != (5, 2) or sand3d.__version__ != '1.7.0':
        raise RuntimeError('Unexpected Blender or Sand3D version.')
    tree = ast.parse(source)
    bpy.ops.wm.read_factory_settings(use_empty=True)
    namespace = {'__name__': '__main__'}
    exec(compile(source, '<Sand3D source>', 'exec'), namespace)
    if not any(obj.type == 'MESH' for obj in bpy.context.scene.objects):
        callable_parts = [node.name for node in tree.body if isinstance(node, ast.FunctionDef)
                          and len(node.args.posonlyargs) + len(node.args.args) == len(node.args.defaults)
                          and all(value is not None for value in node.args.kw_defaults)]
        if callable_parts:
            namespace['build' if 'build' in callable_parts else callable_parts[0]]()
    bpy.context.view_layer.update()


def preview(path):
    right = Vector((1, -1, 0)).normalized()
    depth = Vector((1, 1, 0.9)).normalized()
    up = right.cross(depth)
    light = Vector((0.2, -0.5, 1)).normalized()
    triangles = []
    graph = bpy.context.evaluated_depsgraph_get()
    for obj in bpy.context.scene.objects:
        if obj.type != 'MESH':
            continue
        evaluated = obj.evaluated_get(graph)
        mesh = evaluated.to_mesh()
        try:
            mesh.calc_loop_triangles()
            if len(triangles) + len(mesh.loop_triangles) > MAX_PREVIEW_TRIANGLES:
                raise ValueError('Model geometry exceeds the preview limit.')
            vertices = [evaluated.matrix_world @ v.co for v in mesh.vertices]
            projected = [(v.dot(right), v.dot(up), v.dot(depth)) for v in vertices]
            for tri in mesh.loop_triangles:
                a, b, c = (vertices[i] for i in tri.vertices)
                normal = (b - a).cross(c - a)
                if normal.length == 0:
                    continue
                normal.normalize()
                shade = 0.62 + 0.38 * abs(normal.dot(light))
                material = mesh.materials[tri.material_index] if tri.material_index < len(mesh.materials) else None
                rgb = tuple(material.diffuse_color[:3]) if material else (0.32, 0.57, 0.75)
                color = tuple(int(255 * min(1.0, max(0.0, channel)) ** 0.5 * shade) for channel in rgb)
                points = tuple(projected[i] for i in tri.vertices)
                triangles.append((sum(p[2] for p in points) / 3, points, color))
        finally:
            evaluated.to_mesh_clear()
    if not triangles:
        raise ValueError('Sand3D produced no visible mesh.')
    xmin = min(p[0] for _, points, _ in triangles for p in points)
    xmax = max(p[0] for _, points, _ in triangles for p in points)
    ymin = min(p[1] for _, points, _ in triangles for p in points)
    ymax = max(p[1] for _, points, _ in triangles for p in points)
    dimension = max(xmax - xmin, ymax - ymin)
    if not math.isfinite(dimension) or dimension <= 0:
        raise ValueError('Sand3D produced invalid geometry.')
    scale = 0.83 * PREVIEW_SIZE / dimension
    cx, cy = (xmax + xmin) / 2, (ymax + ymin) / 2
    image = Image.new('RGB', (PREVIEW_SIZE, PREVIEW_SIZE), (23, 28, 38))
    draw = ImageDraw.Draw(image)
    for _, points, color in sorted(triangles, key=lambda triangle: triangle[0]):
        draw.polygon([(PREVIEW_SIZE / 2 + (x - cx) * scale, PREVIEW_SIZE / 2 - (y - cy) * scale)
                      for x, y, _ in points], fill=color)
    image.save(path, format='PNG')


def main():
    folder = Path(sys.argv[sys.argv.index('--') + 1])
    build_scene((folder / 'source.py').read_text(encoding='utf-8'))
    preview(folder / 'preview.png')
    roots = [obj for obj in bpy.context.scene.objects if obj.parent is None]
    root = roots[0] if len(roots) == 1 else sand3d.group('Fluxibri model', *roots)
    sand3d.export(root, folder / 'model.glb')


if __name__ == '__main__':
    main()
